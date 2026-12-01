## ca service-tokens create

Create a service-account token

### Synopsis

Creates a token for scripts and CI that outlives a sign-in. It prints the secret once, alone on stdout, and everything else on stderr, so `TOKEN=$(ca service-tokens create ...)` captures just the secret. The secret cannot be read again: store it now.

The token can carry only scopes your own sign-in holds, and never a tokens scope. --level is what it may do beyond its scopes: viewer, operator, admin or none. --expires is required and at most 365 days away: Nd, Nh or an RFC 3339 date. The secret is printed whatever --output or --quiet says.

Creating a token is a protected action, so it needs a sign-in with the protected:tokens scope, which `ca auth login --no-device --scope protected:tokens` gives. A device sign-in cannot hold it, and a service token or personal API token cannot create another token. Listing and revoking tokens need read:tokens and write:tokens, which a default sign-in leaves out: add them with --scope.

--save-profile NAME stores the token as a profile instead of printing it, so `ca --profile NAME ...` uses it, as CLOUDAFRICA_TOKEN would (a service token needs no pairing). The profile file holds the token in plain text with the token's full level: use it on a dedicated, single-user machine, or pipe the secret to `ca auth login --with-token` on the machine that needs it. It replaces an existing profile only with --force.

```
ca service-tokens create [flags]
```

### Examples

```
  ca service-tokens create --name ci-deploy --scope read:compute --scope write:compute \
    --level operator --expires 90d
```

### Options

```
      --expires string        when the token stops working: Nd, Nh or an RFC 3339 date, at most 365 days away (required)
      --force                 with --save-profile, replace a profile that already exists
  -h, --help                  help for create
      --level string          what the token may do beyond its scopes: viewer, operator, admin, none (default "none")
      --name string           name for the token, unique among the account's service tokens (required)
      --project string        limit the token to this project, by name or id
      --save-profile string   store the token as this profile instead of printing it
      --scope strings         scope the token carries, such as read:compute (repeatable, required)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca service-tokens](ca_service-tokens.md)	 - Manage service-account tokens

