package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	cloudafrica "github.com/CloudAfrica/cloudafrica-go"

	"github.com/CloudAfrica/cloudafrica-cli/internal/auth"
	"github.com/CloudAfrica/cloudafrica-cli/internal/output"
	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
)

// maxTokenInput caps what `ca auth login --with-token` reads from stdin: a secret is a few dozen
// bytes, so anything larger is the wrong input.
const maxTokenInput = 4096

// errProfileExists refuses to replace a profile that holds something worth keeping.
var errProfileExists = errors.New("profile already exists")

// revokeNeeds names what `service-tokens revoke` requires: the default sign-in holds neither scope, and
// the token is looked up (read:tokens) before it is revoked (write:tokens).
const revokeNeeds = "from a sign-in that holds read:tokens and write:tokens"

// saveTokenProfile stores p, a token profile, as name. An existing profile is replaced only
// with force, because a sign-in's refresh token or another token would be lost with it.
// Under the profile lock, so a refresh in another process cannot save over it. A sign-in replaced
// under force is revoked, as login revokes the grant it replaces.
func (a *App) saveTokenProfile(ctx context.Context, name string, p *profile.Profile, force bool) error {
	old, err := a.replaceProfileLocked(ctx, name, p, force)
	if err != nil {
		return err
	}
	if old != nil && old.RefreshToken != "" {
		if err := a.revokeOld(ctx, old); err != nil {
			fmt.Fprintf(a.Stderr, "Warning: the previous session for this profile could not be revoked (%v); "+
				"remove it under Connected apps in the portal.\n", err)
		}
	}
	return nil
}

// replaceProfileLocked saves p as name under the profile lock and returns the profile it replaced,
// nil if there was none or it was unreadable.
func (a *App) replaceProfileLocked(ctx context.Context, name string, p *profile.Profile, force bool) (*profile.Profile, error) {
	release, err := a.Store.Lock(ctx, name)
	if err != nil {
		return nil, err
	}
	defer release()
	old, lerr := a.Store.Load(name)
	if lerr != nil {
		old = nil
	}
	if !force {
		switch {
		case errors.Is(lerr, profile.ErrNotFound):
		case lerr == nil, errors.Is(lerr, profile.ErrCorrupt):
			return nil, &hintedError{
				err: fmt.Errorf("%w: %q", errProfileExists, name),
				hint: "Pick another name, or add --force to replace it. `" + profileCmd(a.exe()+" auth logout", name) +
					"` removes a sign-in first.",
			}
		default:
			return nil, lerr
		}
	}
	return old, a.Store.Save(name, p)
}

// newTokenProfile is the profile for a token read from an API: the account it is bound to, its
// id and its expiry. endpoint is the API that accepted it.
func newTokenProfile(endpoint, token string, acct *tokenAccount) *profile.Profile {
	p := &profile.Profile{Endpoint: endpoint, AccessToken: token, Type: profile.TypeToken}
	if acct != nil {
		p.AccountID, p.AccountName, p.TokenID, p.Expiry = acct.id, acct.name, acct.tokenID, acct.expiresAt
		p.Scope = strings.Join(acct.scopes, " ")
	}
	return p
}

// tokenAccount is what GET /v1/account says about the calling token.
type tokenAccount struct {
	id, name, tokenID string
	scopes            []string
	expiresAt         time.Time // zero: the token has no expiry
}

// fetchTokenAccount asks the API who token is: the account it is bound to, its id, scopes and expiry.
func (a *App) fetchTokenAccount(ctx context.Context, endpoint, token string) (*tokenAccount, error) {
	c, err := a.newClient(endpoint, cloudafrica.StaticToken(token), "")
	if err != nil {
		return nil, err
	}
	r, err := c.API.GetAccountWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if err := cloudafrica.CheckResponse(r.HTTPResponse, r.Body); err != nil {
		return nil, err
	}
	d := r.JSON200
	if d == nil {
		return nil, errors.New("empty account response")
	}
	out := &tokenAccount{id: deref(d.AccountId), name: deref(d.AccountName), tokenID: deref(d.TokenId)}
	if d.Scopes != nil {
		out.scopes = *d.Scopes
	}
	if d.ExpiresAt != nil {
		out.expiresAt = d.ExpiresAt.UTC()
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// readTokenSecret reads a token from stdin: one value, whitespace around it ignored.
func (a *App) readTokenSecret() (string, error) {
	data, err := io.ReadAll(io.LimitReader(a.Stdin, maxTokenInput+1))
	if err != nil {
		return "", fmt.Errorf("reading the token from stdin: %w", err)
	}
	if len(data) > maxTokenInput {
		return "", usageErr(fmt.Errorf("the input on stdin is over %d bytes, which is not a token", maxTokenInput))
	}
	tok := strings.TrimSpace(string(data))
	switch {
	case tok == "":
		return "", usageErr(errors.New("no token on stdin: pipe it in, for example " +
			"`ca service-tokens create ... | ssh host 'ca auth login --with-token'`"))
	case strings.ContainsAny(tok, " \t\r\n"):
		return "", usageErr(errors.New("stdin holds more than one value; it must be the token alone"))
	}
	return tok, nil
}

// loginWithToken reads a token from stdin, checks it against the API and stores it as profile name.
// The endpoint is CLOUDAFRICA_ENDPOINT, else the existing profile's, else the default.
func (a *App) loginWithToken(ctx context.Context, name string, force bool) error {
	endpoint := a.envEndpoint()
	if endpoint == "" {
		// Replacing a profile keeps its endpoint, as a sign-in does; an unreadable one falls to the default.
		if cur, err := a.Store.Load(name); err == nil {
			endpoint = cur.Endpoint
		}
	}
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	// Before reading the token: nothing the user pipes in is sent over a transport that is not TLS.
	if err := auth.RequireTLS(endpoint); err != nil {
		return usageErr(err)
	}
	tok, err := a.readTokenSecret()
	if err != nil {
		return err
	}
	acct, err := a.fetchTokenAccount(ctx, endpoint, tok)
	if err != nil {
		var ae *cloudafrica.APIError
		if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
			return fmt.Errorf("%w: %s did not accept the token (it may be expired, revoked or for another "+
				"environment); nothing was saved", auth.ErrLoginRequired, endpoint)
		}
		return fmt.Errorf("checking the token: %w; nothing was saved", err)
	}
	p := newTokenProfile(endpoint, tok, acct)
	if err := a.saveTokenProfile(ctx, name, p, force); err != nil {
		return err
	}
	fmt.Fprintf(a.Stderr, "Saved the token as profile %q%s.\n", name, tokenProfileSummary(p))
	return nil
}

// tokenProfileSummary is " for <account>, valid until <expiry>" for a note about p.
func tokenProfileSummary(p *profile.Profile) string {
	var parts []string
	if who := cmp.Or(p.AccountName, p.AccountID); who != "" {
		parts = append(parts, "for "+who)
	}
	if !p.Expiry.IsZero() {
		parts = append(parts, "valid until "+p.Expiry.UTC().Format(time.RFC3339))
	}
	if len(parts) == 0 {
		return ""
	}
	return " " + strings.Join(parts, ", ")
}

// tokenProfileName is the selected profile's name when it holds a token and no CLOUDAFRICA_TOKEN
// overrides it, else "".
func (a *App) tokenProfileName() string {
	if strings.TrimSpace(a.Getenv("CLOUDAFRICA_TOKEN")) != "" {
		return ""
	}
	name, err := a.profileName()
	if err != nil {
		return ""
	}
	if p, err := a.Store.Load(name); err == nil && p.IsToken() {
		return name
	}
	return ""
}

// limitedProfile is the name and scope set of the selected profile when it is signed in with --only-scope
// ("" when it is not, or CLOUDAFRICA_TOKEN supplies the credential).
func (a *App) limitedProfile() (string, []string) {
	if strings.TrimSpace(a.Getenv("CLOUDAFRICA_TOKEN")) != "" {
		return "", nil
	}
	name, err := a.profileName()
	if err != nil {
		return "", nil
	}
	if p, err := a.Store.Load(name); err == nil && !p.IsToken() && len(p.OnlyScopes) > 0 {
		return name, p.OnlyScopes
	}
	return "", nil
}

// tokenProfileHint is the remedy under a refusal of the token stored in profile name. A token profile
// is never signed in again or paired, so the remedy is a new token.
func (a *App) tokenProfileHint(err error, name string) string {
	var he *hintedError
	if errors.As(err, &he) {
		return he.hint
	}
	fresh := "Create a new token with `" + a.exe() + " service-tokens create`, or in the portal, and save it with `" +
		profileCmd(a.exe()+" auth login --with-token --force", name) + "`."
	if slug, ok := stepUpSlug(err); ok {
		sc := refusedScope(err)
		if slug == "insufficient-scope" && sc != "" {
			return "The token in profile " + name + " was not granted " + sc + ". " + fresh
		}
		return "The token in profile " + name + " cannot do this action, and a profile cannot be paired. " + fresh +
			" A personal token that needs pairing must be used as CLOUDAFRICA_TOKEN instead."
	}
	if sc := missingOrdinaryScope(err); sc != "" {
		return "The token in profile " + name + " was not granted " + sc + ". " + fresh
	}
	var ae *cloudafrica.APIError
	if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
		return "The token in profile " + name + " was refused: it may have expired or been revoked. " + fresh
	}
	return ""
}

// tokenProfileSession is the session for the token profile name: the token is sent over TLS, never
// refreshed and never paired: the profile carries no elevation, and session refuses
// CLOUDAFRICA_ELEVATION without CLOUDAFRICA_TOKEN before it gets here. A token past its expiry is refused
// here rather than sent, so the failure names the profile.
func (a *App) tokenProfileSession(name string, p *profile.Profile) (*session, error) {
	if err := auth.RequireTLS(p.Endpoint); err != nil {
		return nil, usageErr(err)
	}
	if p.AccessToken == "" {
		return nil, usageErr(fmt.Errorf("profile %q holds no token; save one with `%s`", name,
			profileCmd(a.exe()+" auth login --with-token --force", name)))
	}
	src := a.tokenProfileSource(name, p, time.Now)
	if _, err := src.Token(context.Background()); err != nil {
		return nil, err
	}
	c, err := a.newClient(p.Endpoint, src, "")
	if err != nil {
		return nil, err
	}
	return &session{name: name, endpoint: p.Endpoint, tokenProfile: true, scope: p.Scope, tokens: src, client: c}, nil
}

// tokenProfileSource supplies the token of profile name on every request, and refuses it once it has
// expired: a client that outlives the session (`operations wait` polls) must not send an expired token.
func (a *App) tokenProfileSource(name string, p *profile.Profile, now func() time.Time) cloudafrica.TokenSource {
	return cloudafrica.TokenSourceFunc(func(context.Context) (string, error) {
		if !p.Expiry.IsZero() && !now().Before(p.Expiry) {
			return "", &hintedError{
				err: fmt.Errorf("%w: the token in profile %q expired at %s", auth.ErrLoginRequired, name,
					p.Expiry.UTC().Format(time.RFC3339)),
				hint: "Create a new token with `" + a.exe() + " service-tokens create`, or in the portal, and save it with `" +
					profileCmd(a.exe()+" auth login --with-token --force", name) + "`.",
			}
		}
		return p.AccessToken, nil
	})
}

// printTokenProfileStatus is `ca auth status` for a profile that holds a token. It never prints the secret.
func (a *App) printTokenProfileStatus(pr output.Printer, name string, p *profile.Profile) error {
	expires := "never"
	v := map[string]any{
		"profile": name, "type": profile.TypeToken, "endpoint": p.Endpoint, "accountId": p.AccountID,
		"accountName": p.AccountName, "scope": p.Scope, "tokenId": p.TokenID,
	}
	if !p.Expiry.IsZero() {
		expires = p.Expiry.Local().Format(time.RFC3339)
		v["expiresAt"] = p.Expiry.UTC().Format(time.RFC3339)
		if !time.Now().Before(p.Expiry) {
			expires += " (expired)"
		}
	}
	rows := [][]string{
		{"Profile", name},
		{"Credential", "API token"},
		{"Account", fmt.Sprintf("%s (%s)", orUnknown(p.AccountName), p.AccountID)},
	}
	if p.Scope != "" {
		rows = append(rows, []string{"Scopes", p.Scope})
	}
	if p.TokenID != "" {
		rows = append(rows, []string{"Token id", p.TokenID})
	}
	rows = append(rows, []string{"Expires", expires})
	if p.Endpoint != DefaultEndpoint {
		rows = append(rows, []string{"Endpoint", p.Endpoint})
	}
	return pr.Print(output.Result{Value: v, Rows: rows, IDs: []string{name}})
}

// tokenStillValid is the note after a token profile is removed: removing it does not revoke the token.
func tokenStillValid(exe string, p *profile.Profile) string {
	until := "until it is revoked"
	if !p.Expiry.IsZero() {
		until = "until " + p.Expiry.UTC().Format(time.RFC3339)
	}
	revoke := "revoke it in the portal"
	if p.TokenID != "" {
		revoke = "revoke it with `" + exe + " service-tokens revoke " + p.TokenID +
			"` (" + revokeNeeds + "), or in the portal"
	}
	return "The token is still valid " + until + "; " + revoke + "."
}
