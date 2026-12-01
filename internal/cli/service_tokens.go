package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	cloudafrica "github.com/CloudAfrica/cloudafrica-go"

	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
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
		save    string
		force   bool
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a service-account token",
		Long: "Creates a token for scripts and CI that outlives a sign-in. It prints the secret once, alone on " +
			"stdout, and everything else on stderr, so `TOKEN=$(ca service-tokens create ...)` captures just the " +
			"secret. The secret cannot be read again: store it now.\n\n" +
			"The token can carry only scopes your own sign-in holds, and never a tokens scope. --level is what it " +
			"may do beyond its scopes: viewer, operator, admin or none. --expires is required and at most 365 days " +
			"away: Nd, Nh or an RFC 3339 date. The secret is printed whatever --output or --quiet says.\n\n" +
			"Creating a token is a protected action, so it needs a sign-in with the protected:tokens scope, which " +
			"`ca auth login --no-device --scope protected:tokens` gives. A device sign-in cannot hold it, and a " +
			"service token or personal API token cannot create another token. Listing and revoking tokens need " +
			"read:tokens and write:tokens, which a default sign-in leaves out: add them with --scope.\n\n" +
			"--save-profile NAME stores the token as a profile instead of printing it, so `ca --profile NAME ...` " +
			"uses it, as CLOUDAFRICA_TOKEN would (a service token needs no pairing). The profile file holds the token in plain text with the " +
			"token's full level: use it on a dedicated, single-user machine, or pipe the secret to " +
			"`ca auth login --with-token` on the machine that needs it. It replaces an existing profile only " +
			"with --force.",
		Example: "  ca service-tokens create --name ci-deploy --scope read:compute --scope write:compute \\\n" +
			"    --level operator --expires 90d",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireFlags(cmd, "name", "scope"); err != nil {
				return err
			}
			// Checked before the session, whose refusal would say to use a token that has the scope.
			if strings.TrimSpace(a.Getenv("CLOUDAFRICA_TOKEN")) != "" {
				return usageErr(a.tokenCannotCreate())
			}
			if err := a.checkSaveProfile(cmd, save, force); err != nil {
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
			return a.withSession(cmd.Context(), func(s *session) error {
				if s.tokenProfile {
					return usageErr(fmt.Errorf("profile %q holds an API token, which cannot create service tokens, "+
						"because only an interactive sign-in can hold %s; use a profile made by `%s`", s.name,
						protectedTokensScope, a.exe()+" auth login --no-device --scope "+protectedTokensScope))
				}
				if save != "" && strings.EqualFold(save, s.name) {
					return usageErr(fmt.Errorf("--save-profile %q is, or differs only by case from, the profile this "+
						"command signs in with: saving the token there would replace the sign-in", save))
				}
				if project != "" {
					id, _, err := a.resolveName(cmd.Context(), s, "project", project)
					if err != nil {
						return err
					}
					req.ProjectId = &id
				}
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
						"revoke it with `" + profileCmd(a.exe()+" service-tokens list", s.name) + "` and `" +
						profileCmd(a.exe()+" service-tokens revoke <id>", s.name) + "` (" + revokeNeeds + "), then create it again")
				}
				if save != "" {
					return a.saveCreatedToken(cmd.Context(), s, save, force, req, c)
				}
				// The secret goes out first and its failure is the error: a failed note on stderr must not
				// cost the only copy of it.
				if _, err := fmt.Fprintln(a.Stdout, *c.Token); err != nil {
					return &hintedError{
						err: fmt.Errorf("the token was created but its secret could not be written: %w", err),
						hint: fmt.Sprintf("The secret cannot be read again. Revoke the token with `%s` (%s), then create it again.",
							profileCmd(a.exe()+" service-tokens revoke "+*c.Id, s.name), revokeNeeds),
					}
				}
				_, _ = fmt.Fprintf(a.Stderr, "Created service token %s (id %s), valid until %s.\n"+
					"The secret is printed once. Revoke the token with `%s` (%s).\n",
					req.Name, *c.Id, req.ExpiresAt.UTC().Format(time.RFC3339),
					profileCmd(a.exe()+" service-tokens revoke "+*c.Id, s.name), revokeNeeds)
				return nil
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&req.Name, "name", "", "name for the token, unique among the account's service tokens (required)")
	f.StringSliceVar(&scopes, "scope", nil, "scope the token carries, such as read:compute (repeatable, required)")
	f.StringVar(&level, "level", "none", "what the token may do beyond its scopes: "+strings.Join(serviceTokenLevels, ", "))
	f.StringVar(&expires, "expires", "", "when the token stops working: Nd, Nh or an RFC 3339 date, at most 365 days away (required)")
	f.StringVar(&project, "project", "", "limit the token to this project, by name or id")
	f.StringVar(&save, "save-profile", "", "store the token as this profile instead of printing it")
	f.BoolVar(&force, "force", false, "with --save-profile, replace a profile that already exists")
	return cmd
}

// tokenCannotCreate refuses a create made with CLOUDAFRICA_TOKEN: only an interactive sign-in can hold
// protected:tokens, so no API token can.
func (a *App) tokenCannotCreate() error {
	name, err := a.profileName()
	if err != nil {
		return err
	}
	return fmt.Errorf("a CLOUDAFRICA_TOKEN cannot create service tokens, because only an interactive sign-in can "+
		"hold %s; unset it and run `%s`", protectedTokensScope,
		profileCmd(a.exe()+" auth login --no-device --scope "+protectedTokensScope, name))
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

// checkSaveProfile validates --save-profile and --force before the token is created, so a name that
// would be refused is refused while no token exists.
func (a *App) checkSaveProfile(cmd *cobra.Command, save string, force bool) error {
	if save == "" {
		if force || cmd.Flags().Changed("save-profile") {
			return usageErr(errors.New("--force is for --save-profile, and --save-profile needs a name"))
		}
		return nil
	}
	if err := profile.ValidateName(save); err != nil {
		return usageErr(err)
	}
	if force {
		return nil
	}
	switch _, err := a.Store.Load(save); {
	case errors.Is(err, profile.ErrNotFound):
		return nil
	case err == nil, errors.Is(err, profile.ErrCorrupt):
		return &hintedError{
			err:  fmt.Errorf("%w: %q", errProfileExists, save),
			hint: "Pick another name, or add --force to replace it.",
		}
	default:
		return err
	}
}

// saveCreatedToken stores a token just created as profile name and says so on stderr. The secret is
// not printed, unless the profile cannot be saved: the API will not show it again, so it goes to stdout
// with the error rather than being lost.
func (a *App) saveCreatedToken(ctx context.Context, s *session, name string, force bool,
	req cloudafrica.PublicServiceTokenCreateRequest, c *cloudafrica.PublicServiceTokenCreatedDto) error {
	token := *c.Token
	acct, aerr := a.fetchTokenAccount(ctx, s.endpoint, token)
	if aerr != nil {
		fmt.Fprintf(a.Stderr, "Warning: could not read the account of the new token: %v\n", aerr)
	}
	p := newTokenProfile(s.endpoint, token, acct)
	p.TokenID = *c.Id
	p.Expiry = req.ExpiresAt.UTC()
	if p.Scope == "" {
		p.Scope = strings.Join(req.Scopes, " ")
	}
	if err := a.saveTokenProfile(ctx, name, p, force); err != nil {
		if _, werr := fmt.Fprintln(a.Stdout, token); werr != nil {
			return &hintedError{
				err: fmt.Errorf("the token was created but neither saved (%v) nor printed (%v)", err, werr),
				hint: fmt.Sprintf("The secret cannot be read again. Revoke the token with `%s` (%s), then create it again.",
					profileCmd(a.exe()+" service-tokens revoke "+*c.Id, s.name), revokeNeeds),
			}
		}
		return &hintedError{
			err: fmt.Errorf("the token was created but profile %q could not be saved: %w", name, err),
			hint: "The secret is on stdout, the only copy: store it now, for example with `" +
				a.withEndpoint(a.exe()+" auth login --with-token --profile "+name+" --force", s.endpoint) + "`.",
		}
	}
	fmt.Fprintf(a.Stderr, "Created service token %s (id %s), valid until %s.\n"+
		"Saved it as profile %q, which holds it in plain text: `%s` uses it. Revoke the token with `%s` (%s).\n",
		req.Name, *c.Id, req.ExpiresAt.UTC().Format(time.RFC3339), name,
		a.exe()+" --profile "+name+" vms list",
		profileCmd(a.exe()+" service-tokens revoke "+*c.Id, s.name), revokeNeeds)
	return nil
}
