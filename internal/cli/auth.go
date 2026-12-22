package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	cloudafrica "github.com/CloudAfrica/cloudafrica-go"

	"github.com/CloudAfrica/cloudafrica-cli/internal/auth"
	"github.com/CloudAfrica/cloudafrica-cli/internal/output"
	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
)

// defaultScopes is what every sign-in requests: the read: and write: scopes
// of every API operation the CLI covers or has pending for a later slice
// (generated), so a sign-in made now also covers commands added later; and the protected:
// scopes of its commonest protected actions. Holding a protected: scope is
// not enough for a protected action: the sign-in must also be paired, which
// approving the consent page does (a CLOUDAFRICA_TOKEN is paired by `ca auth elevate`).
//
// The tokens scopes are left out: a sign-in that can list, revoke or create service tokens asks for them
// by name (--scope). A refusal from a `ca service-tokens` command names the scope to add.
var defaultScopes = append(slices.DeleteFunc(slices.Clone(genScopes), func(s string) bool {
	return strings.HasSuffix(s, ":tokens")
}),
	"protected:compute", "protected:network", "protected:backup", "protected:s3")

// protectedTokensScope creates service tokens. The device sign-in never carries it.
const protectedTokensScope = "protected:tokens"

const (
	elevatePollDefault    = 2 * time.Second
	elevateTimeoutDefault = 5 * time.Minute
	elevateLabel          = "CloudAfrica CLI (ca)"
	elevateTokenLabel     = "CloudAfrica CLI (ca) — API token"
)

func (a *App) authCmd() *cobra.Command {
	cmd := group("auth", "Sign in, sign out and list profiles")
	var extra, only []string
	var accountID string
	var device, noDevice, withToken, force bool
	login := &cobra.Command{
		Use:   "login",
		Short: "Sign in through the browser",
		Example: "  ca auth login\n" +
			"  ca auth login --profile globex\n" +
			"  ca service-tokens create --name build-01 --scope read:compute --expires 90d \\\n" +
			"    | ssh build-01 'ca auth login --with-token --profile ci'",
		Long: "Sign in through the browser and store the session in a profile. With --device, or by default over " +
			"SSH and on Linux or BSD without a display, ca prints a URL and a code to use in a browser on any " +
			"machine; --no-device keeps the browser on this one. With one account, the sign-in is for it. One " +
			"profile holds one account: with several, the sign-in is for the account open in the portal in " +
			"the browser that approves it, so open it there first, then sign in under its own --profile. The " +
			"consent page names the account: press Deny if it is the wrong one. --account names the account by id " +
			"instead, and moves a signed-in profile to it. Without it, signing in again to a profile stays in " +
			"the account it is signed in to. Approving a " +
			"sign-in that holds a protected: scope also allows protected actions such as vms delete, for the " +
			"account's elevation window; choose a Write level or lower on the consent page to leave them off.\n\n" +
			"With --with-token it reads an API token from stdin instead, checks it against the API and stores it " +
			"as the profile, which then sends it as CLOUDAFRICA_TOKEN would for a token that needs no pairing: a " +
			"personal token with a protected: scope must be paired, so use CLOUDAFRICA_TOKEN for it. The token never " +
			"goes on the command line, so it stays out of shell history. It replaces an existing profile only with " +
			"--force.",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if force && !withToken {
				return usageErr(errors.New("--force is for --with-token"))
			}
			if withToken {
				for _, f := range []string{"device", "no-device", "scope", "only-scope", "account"} {
					if cmd.Flags().Changed(f) {
						return usageErr(fmt.Errorf("--with-token cannot be used with --%s", f))
					}
				}
				name, err := a.profileName()
				if err != nil {
					return err
				}
				return a.loginWithToken(cmd.Context(), name, force)
			}
			flow := flowAuto
			switch {
			case device && noDevice:
				return usageErr(errors.New("--device and --no-device cannot be used together"))
			case device:
				flow = flowDevice
			case noDevice:
				flow = flowLoopback
			}
			name, err := a.profileName()
			if err != nil {
				return err
			}
			if len(only) > 0 && len(extra) > 0 {
				return usageErr(errors.New("--only-scope and --scope cannot be used together"))
			}
			_, err = a.login(cmd.Context(), name, accountID, flow, only, extra...)
			return err
		},
	}
	login.Flags().StringArrayVar(&extra, "scope", nil, "also request this scope, e.g. protected:billing "+
		"(repeatable; kept for every later sign-in of this profile)")
	login.Flags().StringArrayVar(&only, "only-scope", nil, "request only this scope, in a profile of its own, e.g. "+
		"read:ai-platform (repeatable; every later sign-in of this profile asks for exactly these)")
	login.Flags().StringVar(&accountID, "account", "", "sign in to this account id (default: the account this "+
		"profile is already signed in to)")
	login.Flags().BoolVar(&device, "device", false, "sign in with a code, using a browser on any machine")
	login.Flags().BoolVar(&noDevice, "no-device", false, "sign in through a browser on this machine")
	login.Flags().BoolVar(&withToken, "with-token", false, "read an API token from stdin and store it as the profile")
	login.Flags().BoolVar(&force, "force", false, "with --with-token, replace a profile that already exists")
	elevate := &cobra.Command{
		Use:     "elevate",
		Short:   "Allow protected actions (such as vms delete) for this sign-in or API token",
		Example: "  ca auth elevate",
		Long: "Allow protected actions for the selected profile's sign-in (a profile that holds an API token is " +
			"refused: set CLOUDAFRICA_TOKEN to a personal token instead). A sign-in that is already paired is " +
			"left alone; otherwise it signs in again with the profile's scopes, because approving a sign-in that " +
			"holds a protected: scope on the consent page pairs it for the account's elevation window, and then " +
			"checks that the sign-in is paired.\n\n" +
			"With CLOUDAFRICA_TOKEN set, it pairs that API token instead: it opens a page in the portal where you " +
			"step up and confirm the code shown here, waits up to 5 minutes for the confirmation, and prints the " +
			"token's secret, alone, on stdout; the pairing lasts for the account's elevation window. " +
			"A script sets it with\n\n" +
			"  CLOUDAFRICA_ELEVATION=$(ca auth elevate) || exit; export CLOUDAFRICA_ELEVATION\n\n" +
			"An existing CLOUDAFRICA_ELEVATION is paired again rather than replaced.",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			if s.envToken {
				return a.elevate(cmd.Context(), s)
			}
			if s.tokenProfile {
				return usageErr(fmt.Errorf("profile %q holds an API token, which `ca auth elevate` cannot pair from a "+
					"profile: a service token needs no pairing; for a personal API token, set CLOUDAFRICA_TOKEN to it", s.name))
			}
			return a.elevateSignIn(cmd.Context(), s)
		},
	}

	status := &cobra.Command{
		Use:   "status",
		Short: "Show the selected profile's sign-in or API token",
		Args:  noArgs,
		RunE:  func(*cobra.Command, []string) error { return a.authStatus() },
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "List profiles",
		Args:  noArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return a.authList() },
	}
	logout := &cobra.Command{
		Use:   "logout",
		Short: "Delete the selected profile and revoke its sign-in (a stored API token is deleted but stays valid)",
		Args:  noArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return a.logout(cmd.Context()) },
	}
	header := &cobra.Command{
		Use:   "header",
		Short: "Print an Authorization header, for a tool that fetches one from a command",
		Example: "  ca auth header --profile memory\n" +
			"  {\"Authorization\":\"Bearer eyJ...\"}",
		Long: "Print the selected profile's Authorization header as a JSON object on stdout, for a tool that runs " +
			"a command to get its request headers (such as Claude Code's headersHelper). An access token that " +
			"is about to expire is refreshed first. It never prompts and never opens a browser. When the " +
			"session has ended, it prints nothing on stdout, names `ca auth login` on stderr and exits 4. " +
			"CLOUDAFRICA_TOKEN, when set, is printed instead of a profile.\n\n" +
			"The header is a bearer credential: keep it out of logs and files.",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return a.authHeader(cmd.Context()) },
	}
	cmd.AddCommand(login, elevate, status, list, logout, header)
	return cmd
}

// login signs name in. The endpoint is CLOUDAFRICA_ENDPOINT, else the
// profile's existing endpoint, else the default. A successful login into an
// existing profile revokes that profile's previous grant: every authorize
// makes a new one, and the old would otherwise stay live in Connected apps.
// A corrupt profile file is replaced, since login is how it gets repaired.
// It returns the flow the sign-in used.
func (a *App) login(ctx context.Context, name, accountID string, flow loginFlow, only []string, extra ...string) (used loginFlow, err error) {
	old, err := a.loadForReplace(name)
	if err != nil {
		return used, err
	}
	if old.IsToken() {
		return used, a.signInWouldReplaceToken(name, old)
	}
	endpoint := a.envEndpoint()
	if endpoint == "" && old != nil {
		endpoint = old.Endpoint
	}
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	// A new profile takes CLOUDAFRICA_ENDPOINT, else DefaultEndpoint, so a hint
	// that suggests one must carry a stored endpoint along.
	newProfileLogin := "ca auth login --profile <name>"
	if a.envEndpoint() == "" && endpoint != DefaultEndpoint {
		newProfileLogin = "CLOUDAFRICA_ENDPOINT=" + endpoint + " " + newProfileLogin
	}
	hc := a.authHTTP()
	meta, err := auth.Discover(ctx, hc, endpoint)
	if err != nil {
		return used, err
	}
	onlyScopes, err := limitedScopes(name, old, only)
	if err != nil {
		return used, err
	}
	if len(onlyScopes) > 0 && len(extra) > 0 {
		return used, usageErr(fmt.Errorf("profile %q is limited to %s: --scope cannot add to it; sign in again with "+
			"--only-scope to change the set", name, strings.Join(onlyScopes, ", ")))
	}
	var extras []string
	if old != nil && len(onlyScopes) == 0 {
		extras = append(extras, old.ExtraScopes...)
	}
	for _, sc := range extra {
		sc = strings.TrimSpace(sc)
		if sc == "" {
			continue
		}
		if !strings.Contains(sc, ":") {
			return used, usageErr(fmt.Errorf("--scope %q is not a scope: use the form read:compute or protected:billing", sc))
		}
		if !slices.Contains(defaultScopes, sc) && !slices.Contains(extras, sc) {
			extras = append(extras, sc)
		}
	}
	scopes := append(slices.Clone(defaultScopes), extras...)
	if len(onlyScopes) > 0 {
		scopes = slices.Clone(onlyScopes)
	}
	accountID = shortAccountID(strings.TrimSpace(accountID))
	reused := false
	if accountID == "" && old != nil && sameOrigin(old.Endpoint, endpoint) && old.AccountID != "" {
		accountID, reused = shortAccountID(old.AccountID), true
	}
	signIn := auth.Login
	used = flowLoopback
	switch {
	case flow == flowDevice && meta.DeviceAuthorizationEndpoint == "":
		return used, fmt.Errorf("%s has no device sign-in; use `%s` on a machine with a browser", endpoint,
			profileCmd(a.exe()+" auth login --no-device", name))
	case flow == flowDevice:
		signIn, used = auth.DeviceLogin, flowDevice
	case flow == flowAuto && a.browserElsewhere() && meta.DeviceAuthorizationEndpoint == "":
		fmt.Fprintf(a.Stderr, "Note: %s has no device sign-in, so the browser must run on this machine.\n", endpoint)
	case flow == flowAuto && a.browserElsewhere():
		signIn, used = auth.DeviceLogin, flowDevice
	}
	if used == flowDevice && slices.Contains(scopes, protectedTokensScope) {
		asked := slices.ContainsFunc(extra, func(sc string) bool { return strings.TrimSpace(sc) == protectedTokensScope })
		remedy := " --scope " + protectedTokensScope
		if slices.Contains(onlyScopes, protectedTokensScope) {
			asked, remedy = true, ""
			if len(only) > 0 {
				for _, sc := range onlyScopes {
					remedy += " --only-scope " + sc
				}
			}
		}
		if asked {
			return used, fmt.Errorf("%s cannot be requested with a device sign-in, because a code typed on another "+
				"machine is how a phished approval looks; use `%s` on a machine with a browser", protectedTokensScope,
				profileCmd(a.exe()+" auth login --no-device"+remedy, name))
		}
		// Only a stored choice from an earlier browser sign-in asks for it: leave it out here.
		fmt.Fprintf(a.Stderr, "Note: a device sign-in cannot hold %s, so this one leaves it out. "+
			"Creating service tokens needs `%s`.\n", protectedTokensScope,
			profileCmd(a.exe()+" auth login --no-device --scope "+protectedTokensScope, name))
		scopes = slices.DeleteFunc(scopes, func(sc string) bool { return sc == protectedTokensScope })
	}
	tok, err := signIn(ctx, hc, meta, auth.LoginOptions{
		Wait:    a.DeviceWait,
		Scopes:  scopes,
		Account: accountID,
		Open:    a.OpenBrowser,
		Out:     a.Stderr,
		Timeout: a.LoginTimeout,
	})
	if err != nil {
		if reused && strings.Contains(err.Error(), "access_denied") {
			return used, &hintedError{
				err: fmt.Errorf("%w: sign-in was declined for account %s (the page refused it, or you pressed Deny)",
					auth.ErrLoginRequired, accountID),
				hint: "That is the account this profile is signed in to. To use another account, open it in the " +
					"portal and sign in under a new profile with `" + newProfileLogin + "`; `" +
					profileCmd("ca auth logout", name) + "` removes this profile.",
			}
		}
		return used, &auth.LoginRequiredError{Profile: name, Reason: err.Error()}
	}
	p := &profile.Profile{
		Endpoint:     endpoint,
		Scope:        tok.Scope,
		ExtraScopes:  extras,
		OnlyScopes:   onlyScopes,
		AccessToken:  tok.AccessToken,
		Expiry:       tok.Expiry(time.Now()),
		RefreshToken: tok.RefreshToken,
	}
	acct, aerr := a.fetchAccount(ctx, endpoint, tok.AccessToken)
	switch {
	case aerr != nil && accountID != "":
		return used, a.rejectSession(ctx, p, fmt.Errorf("%w: could not confirm the session is for account %s (%v); "+
			"nothing was saved", auth.ErrLoginRequired, accountID, aerr), "Sign in again once the API is reachable.")
	case aerr != nil:
		fmt.Fprintf(a.Stderr, "Warning: could not read the account name: %v\n", aerr)
	case accountID != "" && acct.id != accountID:
		return used, a.rejectSession(ctx, p, fmt.Errorf("%w: asked to sign in to account %s but the session is for %s; "+
			"nothing was saved", auth.ErrLoginRequired, accountID, orUnknown(acct.id)),
			"One profile holds one account: open the account you want in the portal, then sign in under its own "+
				"profile with `"+newProfileLogin+"`. An older gateway ignores --account.")
	default:
		p.AccountID, p.AccountName = acct.id, acct.name
	}
	// Under the profile lock, so a refresh in another process cannot
	// overwrite this save; re-read, because that refresh may have rotated the
	// grant being replaced.
	release, err := a.Store.Lock(ctx, name)
	if err != nil {
		return used, err
	}
	if cur, err := a.Store.Load(name); err == nil {
		old = cur
	}
	// The browser flow ran without the lock: a token profile saved meanwhile is not ours to replace.
	if old.IsToken() {
		release()
		herr := a.signInWouldReplaceToken(name, old)
		return used, a.rejectSession(ctx, p, herr.err, herr.hint)
	}
	err = a.Store.Save(name, p)
	release()
	if err != nil {
		return used, err
	}
	if missing := missingScopes(scopes, tok.Scope); len(missing) > 0 {
		remedy := "sign in again and tick them on the consent page"
		if slices.ContainsFunc(missing, featureScope) {
			remedy = "sign in again and tick those the consent page offers. It does not offer the scopes of a " +
				"feature your account lacks"
		}
		fmt.Fprintf(a.Stderr, "Warning: not granted: %s. Commands that need them will be refused; %s.\n",
			strings.Join(missing, ", "), remedy)
	}
	if old != nil && old.RefreshToken != "" && old.RefreshToken != p.RefreshToken {
		if err := a.revokeOld(ctx, old); err != nil {
			fmt.Fprintf(a.Stderr, "Warning: the previous session for this profile could not be revoked (%v); "+
				"remove it under Connected apps in the portal.\n", err)
		}
	}
	who := p.AccountName
	if who == "" {
		who = p.AccountID
	}
	fmt.Fprintf(a.Stderr, "Signed in to %s as profile %q.\n", orUnknown(who), name)
	return used, nil
}

// signInWouldReplaceToken refuses a sign-in over name, which holds the token profile tok.
func (a *App) signInWouldReplaceToken(name string, tok *profile.Profile) *hintedError {
	other := a.withEndpoint(a.exe()+" auth login --profile <name>", tok.Endpoint)
	return &hintedError{
		err: fmt.Errorf("profile %q holds an API token, and a sign-in would replace it", name),
		hint: "Sign in under another profile with `" + other + "`, or run `" +
			profileCmd(a.exe()+" auth logout", name) + "` first to remove the token.",
	}
}

// withEndpoint is cmd run against endpoint. A new profile takes CLOUDAFRICA_ENDPOINT, else
// DefaultEndpoint, so a command that must reach another endpoint carries it along.
func (a *App) withEndpoint(cmd, endpoint string) string {
	if a.envEndpoint() == "" && endpoint != DefaultEndpoint {
		return "CLOUDAFRICA_ENDPOINT=" + endpoint + " " + cmd
	}
	return cmd
}

// limitedScopes is the scope set a sign-in of old is limited to: the scopes named by --only-scope, else the
// set old already has, else nil. --only-scope never narrows a full sign-in, so a developer's everyday
// profile cannot be limited by a missing --profile.
func limitedScopes(name string, old *profile.Profile, only []string) ([]string, error) {
	var out []string
	for _, sc := range only {
		sc = strings.TrimSpace(sc)
		switch {
		case sc == "":
			continue
		case !strings.Contains(sc, ":"):
			return nil, usageErr(fmt.Errorf("--only-scope %q is not a scope: use the form read:ai-platform", sc))
		case !slices.Contains(out, sc):
			out = append(out, sc)
		}
	}
	if len(out) == 0 {
		if len(only) > 0 {
			return nil, usageErr(errors.New("--only-scope names no scope"))
		}
		if old != nil {
			return slices.Clone(old.OnlyScopes), nil
		}
		return nil, nil
	}
	if old != nil && len(old.OnlyScopes) == 0 {
		return nil, usageErr(fmt.Errorf("profile %q is a full sign-in: --only-scope would narrow it. Sign in under "+
			"its own profile with `ca auth login --profile <name> --only-scope %s`, or run `%s` first",
			name, out[0], profileCmd("ca auth logout", name)))
	}
	return out, nil
}

// authHeader prints the selected credential's Authorization header as JSON. It
// only reads the credential: a session that cannot produce a token is an error
// naming `ca auth login`, never a prompt.
func (a *App) authHeader(ctx context.Context) error {
	s, err := a.session()
	if err != nil {
		return err
	}
	tok, err := s.tokens.Token(ctx)
	if err != nil {
		return err
	}
	if tok == "" {
		return errors.New("the credential holds no token")
	}
	b, err := json.Marshal(map[string]string{"Authorization": "Bearer " + tok})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(a.Stdout, string(b)); err != nil {
		return fmt.Errorf("writing the header to stdout: %w", err)
	}
	return nil
}

// profileCmd is cmd with --profile name, unless name is the default profile.
func profileCmd(cmd, name string) string {
	if name == profile.Default {
		return cmd
	}
	return cmd + " --profile " + name
}

// rejectSession revokes the grant just issued for p, which login will not
// save, and returns err with hint.
func (a *App) rejectSession(ctx context.Context, p *profile.Profile, err error, hint string) error {
	if p.RefreshToken != "" {
		if rerr := a.revokeOld(ctx, p); rerr != nil {
			fmt.Fprintf(a.Stderr, "Warning: the new session could not be revoked (%v); "+
				"remove it under Connected apps in the portal.\n", rerr)
		}
	}
	return &hintedError{err: err, hint: hint}
}

// elevate pairs a CLOUDAFRICA_TOKEN for protected actions: it asks for a pairing
// for a secret (CLOUDAFRICA_ELEVATION, else a new one), opens the confirm page,
// and repeats the request until the answer is paired or the wait runs out. The
// gateway derives the page and code from the secret, so the page is opened
// once. The secret is printed, alone, on stdout once paired, whatever -o says:
// a script captures it with $(...). A profile's sign-in goes through
// elevateSignIn.
func (a *App) elevate(ctx context.Context, s *session) error {
	poll, limit := a.ElevatePoll, a.ElevateTimeout
	if poll <= 0 {
		poll = elevatePollDefault
	}
	if limit <= 0 {
		limit = elevateTimeoutDefault
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	timedOut := func() error {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("the pairing was not confirmed within %s: %w", limit, context.DeadlineExceeded)
		}
		return ctx.Err()
	}
	label, who := elevateLabel, "this sign-in"
	params := &cloudafrica.CreateElevationRequestParams{}
	secret := ""
	if s.envToken {
		label, who = elevateTokenLabel, "this API token"
		secret = s.elevation
		if secret == "" {
			var err error
			if secret, err = newElevationSecret(); err != nil {
				return fmt.Errorf("generating the elevation secret: %w", err)
			}
		}
		params.XCloudAfricaElevation = &secret
	}
	paired := func() error {
		if secret == "" {
			return nil
		}
		if _, err := fmt.Fprintln(a.Stdout, secret); err != nil {
			return fmt.Errorf("writing the elevation secret to stdout: %w", err)
		}
		return nil
	}
	shown := ""
	for {
		r, err := s.client.API.CreateElevationRequestWithResponse(ctx, params,
			cloudafrica.PublicElevationRequestBody{Label: &label})
		if err != nil {
			if ctx.Err() != nil {
				return timedOut()
			}
			return err
		}
		if err := cloudafrica.CheckResponse(r.HTTPResponse, r.Body); err != nil {
			return err
		}
		if r.JSON200 == nil {
			return errors.New("empty elevation response")
		}
		if d := r.JSON200; d.Paired != nil && *d.Paired {
			if shown == "" {
				fmt.Fprintf(a.Stderr, "%s is already allowed protected actions.\n", capitalise(who))
			} else {
				fmt.Fprintf(a.Stderr, "Paired: %s may use protected actions for the elevation window.\n", who)
			}
			return paired()
		}
		page, code := output.S(r.JSON200.Url), output.S(r.JSON200.Code)
		if page == "" {
			return errors.New("the elevation response has neither paired nor a page to confirm on")
		}
		if code == "" {
			return errors.New("the elevation response carries no confirmation code")
		}
		if shown == "" {
			if err := auth.RequireTLS(page); err != nil {
				return fmt.Errorf("refusing the pairing page: %w", err)
			}
			fmt.Fprintf(a.Stderr, "Opening your browser to allow protected actions. If it does not open, visit:\n\n"+
				"  %s\n\nCheck that the page shows the code %s, then confirm it.\n", page, code)
			if a.OpenBrowser != nil {
				if err := a.OpenBrowser(page); err != nil {
					fmt.Fprintf(a.Stderr, "(could not open a browser: %v)\n", err)
				}
			}
			fmt.Fprintln(a.Stderr, "Waiting for confirmation...")
			shown = page
		}
		select {
		case <-ctx.Done():
			return timedOut()
		case <-time.After(poll):
		}
	}
}

// elevateSignIn allows protected actions for a profile's sign-in. A sign-in
// that is already paired is left alone: signing in again would revoke it
// before knowing the new one pairs. Otherwise it signs in again, since
// approving a sign-in that holds a protected: scope pairs it, and asks the API
// whether the new one is paired, waiting out a device sign-in's lag, so it
// never reports a pairing it did not see.
func (a *App) elevateSignIn(ctx context.Context, s *session) error {
	if s.scope != "" && !slices.ContainsFunc(strings.Fields(s.scope), func(sc string) bool {
		return strings.HasPrefix(sc, "protected:")
	}) {
		h := "Run `" + profileCmd("ca auth login", s.name) + "` and tick the protected: scopes on the consent page."
		if len(s.onlyScopes) > 0 {
			h = "Profile " + s.name + " is limited to " + strings.Join(s.onlyScopes, " ") + ", so it cannot be paired. " +
				"Use another profile, or add a protected: scope with `" +
				profileCmd("ca auth login --only-scope <scope> ...", s.name) + "`, naming every scope it needs."
		}
		return &hintedError{err: errNoProtectedScope, hint: h}
	}
	label := elevateLabel
	probe := func(s *session) error {
		r, err := s.client.API.CreateElevationRequestWithResponse(ctx, &cloudafrica.CreateElevationRequestParams{},
			cloudafrica.PublicElevationRequestBody{Label: &label})
		if err != nil {
			return err
		}
		if err := cloudafrica.CheckResponse(r.HTTPResponse, r.Body); err != nil {
			return err
		}
		if r.JSON200 == nil {
			return errors.New("empty elevation response")
		}
		if d := r.JSON200; d.Paired != nil && *d.Paired {
			return nil
		}
		return errStillNotPaired
	}
	switch perr := probe(s); {
	case perr == nil:
		fmt.Fprintln(a.Stderr, "This sign-in is already allowed protected actions.")
		return nil
	case !errors.Is(perr, errStillNotPaired):
		return perr
	}
	used, err := a.login(ctx, s.name, "", loginFlowFor(s, ""), nil)
	if err != nil {
		return err
	}
	if s, err = a.session(); err != nil {
		return err
	}
	err = probe(s)
	if used == flowDevice {
		err = a.awaitPairing(ctx, s, err, probe)
	}
	if errors.Is(err, errStillNotPaired) {
		return &hintedError{err: err, hint: "Run `ca auth login` again and approve a protected: scope, or in the " +
			"portal open Connected apps and choose \"Allow protected actions\"."}
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(a.Stderr, "Paired: this sign-in may use protected actions for the elevation window.")
	return nil
}

// loadForReplace loads a profile about to be replaced: nil when
// it has no file, and nil with a warning when its file is corrupt.
func (a *App) loadForReplace(name string) (*profile.Profile, error) {
	p, err := a.Store.Load(name)
	switch {
	case errors.Is(err, profile.ErrNotFound):
		return nil, nil
	case errors.Is(err, profile.ErrCorrupt):
		fmt.Fprintf(a.Stderr, "Warning: %v; replacing it. Any session it held stays listed under Connected apps "+
			"in the portal.\n", err)
		return nil, nil
	}
	return p, err
}

func (a *App) revokeOld(ctx context.Context, old *profile.Profile) error {
	hc := a.authHTTP()
	meta, err := auth.Discover(ctx, hc, old.Endpoint)
	if err != nil {
		return err
	}
	return auth.Revoke(ctx, hc, meta, old.RefreshToken)
}

// missingScopes lists the requested scopes the token response did not grant.
func missingScopes(requested []string, granted string) []string {
	have := map[string]bool{}
	for _, s := range strings.Fields(granted) {
		have[s] = true
	}
	var out []string
	for _, s := range requested {
		if !have[s] {
			out = append(out, s)
		}
	}
	return out
}

type account struct{ id, name string }

func (a *App) fetchAccount(ctx context.Context, endpoint, token string) (*account, error) {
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
	if r.JSON200 == nil {
		return nil, errors.New("empty account response")
	}
	return &account{id: output.S(r.JSON200.AccountId), name: output.S(r.JSON200.AccountName)}, nil
}

func orUnknown(s string) string {
	if s == "" {
		return "(unknown account)"
	}
	return s
}

func (a *App) authStatus() error {
	pr, err := a.printer()
	if err != nil {
		return err
	}
	if strings.TrimSpace(a.Getenv("CLOUDAFRICA_TOKEN")) != "" {
		ep := a.envEndpoint()
		if ep == "" {
			ep = DefaultEndpoint
		}
		elevation := strings.TrimSpace(a.Getenv(elevationEnv)) != ""
		v := map[string]any{"credential": "CLOUDAFRICA_TOKEN", "endpoint": ep, "elevation": elevation}
		rows := [][]string{{"Credential", "CLOUDAFRICA_TOKEN (overrides profiles; channel and memory-stores refuse it)"}}
		if ep != DefaultEndpoint {
			rows = append(rows, []string{"Endpoint", ep})
		}
		set := "not set"
		if elevation {
			set = elevationEnv + " set"
		}
		rows = append(rows, []string{"Elevation", set})
		return pr.Print(output.Result{Value: v, Rows: rows})
	}
	name, err := a.profileName()
	if err != nil {
		return err
	}
	p, err := a.Store.Load(name)
	if errors.Is(err, profile.ErrNotFound) {
		return &auth.LoginRequiredError{Profile: name, Reason: fmt.Sprintf("profile %q is not signed in", name)}
	}
	if err != nil {
		return err
	}
	if p.IsToken() {
		return a.printTokenProfileStatus(pr, name, p)
	}
	v := map[string]any{
		"profile": name, "endpoint": p.Endpoint, "accountId": p.AccountID, "accountName": p.AccountName,
		"scope": p.Scope, "accessTokenExpiry": p.Expiry.UTC().Format(time.RFC3339),
		"refreshToken": p.RefreshToken != "",
	}
	if len(p.OnlyScopes) > 0 {
		v["onlyScopes"] = p.OnlyScopes
	}
	rows := [][]string{
		{"Profile", name},
		{"Account", fmt.Sprintf("%s (%s)", orUnknown(p.AccountName), p.AccountID)},
		{"Scopes", p.Scope},
		{"Access token expires", p.Expiry.Local().Format(time.RFC3339)},
	}
	if len(p.OnlyScopes) > 0 {
		rows = append(rows, []string{"Limited to", strings.Join(p.OnlyScopes, " ") + " (every sign-in asks for only these)"})
	}
	if p.Endpoint != DefaultEndpoint {
		rows = append(rows, []string{"Endpoint", p.Endpoint})
	}
	if p.RefreshToken == "" {
		rows = append(rows, []string{"Session", "no refresh token: sign in again when the access token expires"})
	}
	return pr.Print(output.Result{Value: v, Rows: rows, IDs: []string{name}})
}

func (a *App) authList() error {
	pr, err := a.printer()
	if err != nil {
		return err
	}
	selected, err := a.profileName()
	if err != nil {
		return err
	}
	names, err := a.Store.Names()
	if err != nil {
		return err
	}
	type row struct {
		Profile      string `json:"profile"`
		Type         string `json:"type,omitempty"`
		Selected     bool   `json:"selected"`
		AccountID    string `json:"accountId,omitempty"`
		AccountName  string `json:"accountName,omitempty"`
		Endpoint     string `json:"endpoint,omitempty"`
		RefreshToken bool   `json:"refreshToken"`
		Expiry       string `json:"expiresAt,omitempty"`
		Error        string `json:"error,omitempty"`
	}
	res := output.Result{Headers: []string{"", "PROFILE", "TYPE", "ACCOUNT", "ENDPOINT", "REFRESH TOKEN", "EXPIRES"}}
	var rows []row
	for _, n := range names {
		r := row{Profile: n, Selected: n == selected}
		p, err := a.Store.Load(n)
		if err != nil {
			r.Error = err.Error()
		} else {
			r.AccountID, r.AccountName, r.Endpoint, r.RefreshToken = p.AccountID, p.AccountName, p.Endpoint, p.RefreshToken != ""
			if p.IsToken() {
				r.Type = profile.TypeToken
				if !p.Expiry.IsZero() {
					r.Expiry = p.Expiry.UTC().Format(time.RFC3339)
				}
			}
		}
		rows = append(rows, r)
		mark, acct, refresh, kind, expires := "", r.AccountName, "yes", "sign-in", "-"
		if r.Selected {
			mark = "*"
		}
		if acct == "" {
			acct = r.AccountID
		}
		if !r.RefreshToken {
			refresh = "no"
		}
		if r.Type == profile.TypeToken {
			kind, refresh, expires = "token", "-", cmp.Or(r.Expiry, "never")
		}
		if r.Error != "" {
			acct, refresh, kind, expires = "(unreadable: "+r.Error+")", "", "", ""
		}
		res.Rows = append(res.Rows, []string{mark, n, kind, acct, r.Endpoint, refresh, expires})
		res.IDs = append(res.IDs, n)
	}
	if rows == nil {
		rows = []row{}
	}
	res.Value = rows
	if len(names) == 0 && pr.Format == output.Table && !pr.Quiet {
		fmt.Fprintln(a.Stderr, "No profiles. Run `ca auth login`.")
		return nil
	}
	return pr.Print(res)
}

func (a *App) logout(ctx context.Context) error {
	name, err := a.profileName()
	if err != nil {
		return err
	}
	// Under the profile lock, so a refresh in another process cannot save
	// the profile back after it is deleted.
	release, err := a.Store.Lock(ctx, name)
	if err != nil {
		return err
	}
	defer release()
	p, err := a.Store.Load(name)
	switch {
	case errors.Is(err, profile.ErrNotFound):
		fmt.Fprintf(a.Stderr, "Profile %q is not signed in.\n", name)
		return nil
	case errors.Is(err, profile.ErrCorrupt):
		fmt.Fprintf(a.Stderr, "Warning: %v; deleting it. Any session it held stays listed under Connected apps "+
			"in the portal.\n", err)
		p = nil
	case err != nil:
		return err
	}
	if p.IsToken() {
		if err := a.Store.Delete(name); err != nil {
			return err
		}
		fmt.Fprintf(a.Stderr, "Removed profile %q.\n%s\n", name, tokenStillValid(a.exe(), p))
		return nil
	}
	if p != nil && p.RefreshToken != "" {
		if err := a.revokeOld(ctx, p); err != nil {
			return fmt.Errorf("revoking the session failed, so the profile was kept: run logout again, remove it "+
				"under Connected apps in the portal, or delete %s: %w", a.Store.Path(name), err)
		}
	}
	if err := a.Store.Delete(name); err != nil {
		return err
	}
	fmt.Fprintf(a.Stderr, "Signed out of profile %q.\n", name)
	return nil
}

var noArgs = func(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usageErr(fmt.Errorf("%s takes no arguments", cmd.CommandPath()))
	}
	return nil
}

// group is a command that only holds subcommands; an unknown subcommand is a usage error.
func group(use, short string) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath()))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
}

// requireFlags is MarkFlagRequired with a usage error (exit 2).
func requireFlags(cmd *cobra.Command, names ...string) error {
	var missing []string
	for _, n := range names {
		if !cmd.Flags().Changed(n) {
			missing = append(missing, "--"+n)
		}
	}
	if len(missing) > 0 {
		return usageErr(fmt.Errorf("missing required flags: %s", strings.Join(missing, ", ")))
	}
	return nil
}

func exactArgs(n int, names string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return usageErr(fmt.Errorf("usage: %s", strings.TrimSpace(cmd.CommandPath()+" "+names)))
		}
		return nil
	}
}

// decodeJSON reads an API response body into v after checking its status.
func decodeJSON(resp *http.Response, v any) error {
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if err := cloudafrica.CheckResponse(resp, data); err != nil {
		return err
	}
	if v == nil {
		return nil
	}
	if len(data) == 0 {
		return fmt.Errorf("HTTP %d with an empty body", resp.StatusCode)
	}
	return json.Unmarshal(data, v)
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
