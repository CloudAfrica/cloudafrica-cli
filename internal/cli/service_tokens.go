package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	cloudafrica "github.com/CloudAfrica/cloudafrica-go"
)

// maxServiceTokenLife is the longest a service token may live, as the API
// enforces it.
const maxServiceTokenLife = 365 * 24 * time.Hour

var serviceTokenLevels = []string{"viewer", "operator", "admin", "none"}

// serviceTokensCmd is the hand-written part of `ca service-tokens`; the
// generated list, get and revoke join it.
func (a *App) serviceTokensCmd() *cobra.Command {
	cmd := group("service-tokens", "Manage service-account tokens")
	cmd.AddCommand(a.serviceTokenCreate())
	return cmd
}

func (a *App) serviceTokenCreate() *cobra.Command {
	var (
		req     cloudafrica.PublicServiceTokenCreateRequest
		scopes  []string
		level   string
		expires string
		project string
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a service-account token",
		Long: "Creates a token for scripts and CI that outlives a sign-in. It prints the secret once, alone on " +
			"stdout, and everything else on stderr, so `TOKEN=$(ca service-tokens create ...)` captures just the " +
			"secret. The secret cannot be read again: store it now.\n\n" +
			"The token can carry only scopes your own sign-in holds. --level is what it may do beyond its scopes: " +
			"viewer, operator, admin or none. --expires is required and at most 365 days away: Nd, Nh or an RFC " +
			"3339 date.\n\n" +
			"Creating a token is a protected action, so it needs a sign-in with the protected:tokens scope, which " +
			"`ca auth login --no-device --scope protected:tokens` gives. A device sign-in cannot hold it, and a " +
			"service token or personal API token cannot create another token.",
		Example: "  ca service-tokens create --name ci-deploy --scope read:compute --scope write:compute \\\n" +
			"    --level operator --expires 90d",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireFlags(cmd, "name", "scope"); err != nil {
				return err
			}
			if expires == "" {
				return usageErr(errors.New("--expires is required: a token lasts at most 365 days (for example --expires 90d)"))
			}
			at, err := parseExpiry(expires, time.Now())
			if err != nil {
				return usageErr(err)
			}
			req.ExpiresAt = at
			req.Scopes = scopes
			if cmd.Flags().Changed("level") {
				if !slices.Contains(serviceTokenLevels, level) {
					return usageErr(fmt.Errorf("--level %q is not one of %s", level, strings.Join(serviceTokenLevels, ", ")))
				}
				req.Level = &level
			}
			if project != "" {
				req.ProjectId = &project
			}
			return a.withSession(cmd.Context(), func(s *session) error {
				// The transport stamps a fresh Idempotency-Key on every write;
				// an empty param leaves that one in place.
				r, err := s.client.API.CreateServiceTokenWithResponse(cmd.Context(),
					&cloudafrica.CreateServiceTokenParams{}, req)
				if err != nil {
					return err
				}
				if err := cloudafrica.CheckResponse(r.HTTPResponse, r.Body); err != nil {
					return err
				}
				c := r.JSON201
				if c == nil || c.Token == nil || *c.Token == "" || c.Id == nil {
					return errors.New("the API created a token but answered without its secret, so it cannot be used: " +
						"revoke it with `ca service-tokens list` and `ca service-tokens revoke <id>`, then create it again")
				}
				if _, err := fmt.Fprintf(a.Stderr, "Created service token %s (id %s), valid until %s.\n"+
					"The secret is printed once. Revoke the token with `ca service-tokens revoke %s`.\n",
					req.Name, *c.Id, req.ExpiresAt.UTC().Format(time.RFC3339), *c.Id); err != nil {
					return err
				}
				_, err = fmt.Fprintln(a.Stdout, *c.Token)
				return err
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&req.Name, "name", "", "name for the token, unique among the account's service tokens (required)")
	f.StringSliceVar(&scopes, "scope", nil, "scope the token carries, such as read:compute (repeatable, required)")
	f.StringVar(&level, "level", "none", "what the token may do beyond its scopes: "+strings.Join(serviceTokenLevels, ", "))
	f.StringVar(&expires, "expires", "", "when the token stops working: Nd, Nh or an RFC 3339 date, at most 365 days away (required)")
	f.StringVar(&project, "project", "", "limit the token to this project id")
	return cmd
}

// parseExpiry reads Nd, Nh or an RFC 3339 date as a time after now and at
// most maxServiceTokenLife away.
func parseExpiry(v string, now time.Time) (time.Time, error) {
	var at time.Time
	switch {
	case strings.HasSuffix(v, "d") || strings.HasSuffix(v, "h"):
		n, err := strconv.Atoi(v[:len(v)-1])
		if err != nil || n <= 0 {
			return time.Time{}, fmt.Errorf("--expires %q is not Nd, Nh or an RFC 3339 date", v)
		}
		unit := time.Hour
		if v[len(v)-1] == 'd' {
			unit = 24 * time.Hour
		}
		if n > int(maxServiceTokenLife/unit) {
			return time.Time{}, fmt.Errorf("--expires %s is over the 365-day limit", v)
		}
		at = now.Add(time.Duration(n) * unit)
	default:
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return time.Time{}, fmt.Errorf("--expires %q is not Nd, Nh or an RFC 3339 date", v)
		}
		at = t
	}
	if !at.After(now) {
		return time.Time{}, fmt.Errorf("--expires %s is in the past", v)
	}
	if at.After(now.Add(maxServiceTokenLife)) {
		return time.Time{}, fmt.Errorf("--expires %s is over the 365-day limit", v)
	}
	return at.UTC(), nil
}
