## ca auth login

Sign in through the browser

### Synopsis

Sign in through the browser and store the session in a profile. With --device, or by default over SSH and on Linux or BSD without a display, ca prints a URL and a code to use in a browser on any machine; --no-device keeps the browser on this one. With one account, the sign-in is for it. One profile holds one account: with several, the sign-in is for the account open in the portal in the browser that approves it, so open it there first, then sign in under its own --profile. The consent page names the account: press Deny if it is the wrong one. --account names the account by id instead, and moves a signed-in profile to it. Without it, signing in again to a profile stays in the account it is signed in to. Approving a sign-in that holds a protected: scope also allows protected actions such as vms delete, for the account's elevation window; choose a Write level or lower on the consent page to leave them off.

With --with-token it reads an API token from stdin instead, checks it against the API and stores it as the profile, which then sends it as CLOUDAFRICA_TOKEN would for a token that needs no pairing: a personal token with a protected: scope must be paired, so use CLOUDAFRICA_TOKEN for it. The token never goes on the command line, so it stays out of shell history. It replaces an existing profile only with --force.

```
ca auth login [flags]
```

### Examples

```
  ca auth login
  ca auth login --profile globex
  ca service-tokens create --name build-01 --scope read:compute --expires 90d \
    | ssh build-01 'ca auth login --with-token --profile ci'
```

### Options

```
      --account string           sign in to this account id (default: the account this profile is already signed in to)
      --device                   sign in with a code, using a browser on any machine
      --force                    with --with-token, replace a profile that already exists
  -h, --help                     help for login
      --no-device                sign in through a browser on this machine
      --only-scope stringArray   request only this scope, in a profile of its own, e.g. read:ai-platform (repeatable; every later sign-in of this profile asks for exactly these)
      --scope stringArray        also request this scope, e.g. protected:billing (repeatable; kept for every later sign-in of this profile)
      --with-token               read an API token from stdin and store it as the profile
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca auth](ca_auth.md)	 - Sign in, sign out and list profiles

