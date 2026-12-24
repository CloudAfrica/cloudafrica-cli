# Automation with service tokens

A sign-in from `ca auth login` is for a person. It needs a browser approval. A script or pipeline that runs unattended uses a **service token** instead. It acts as
itself, carries only the scopes you give it, and stops working at the expiry you set.

## Sign-in or service token

| | Sign-in (`ca auth login`) | Service token |
|---|---|---|
| Acts as | you | the token |
| Created by | a browser approval | `ca service-tokens create`, or the portal |
| Lasts | until you sign out | until its expiry, at most 365 days, or until it is revoked |
| Protected actions | after you approve them | by scope and level alone, with no pairing |

Use a sign-in at a keyboard and a service token in a job. [Signing in and protected
actions](auth.md) covers the sign-in side.

## Scopes and levels

A token carries **scopes**, which name the commands it may run: `read:compute`, `write:compute` and so
on. It also has a **level**, which is what it may do beyond its scopes:

- `viewer` reads.
- `operator` also starts, stops and reboots VMs.
- `admin` also creates, changes and deletes resources.
- `none` has no standing: the token is refused until it is given a level. This is the default, so
  always pass `--level`.

Give a token only the scopes and the level the job needs. A token can carry only scopes your own
sign-in holds, and it can never hold the `tokens` scopes, so no token can create another. A service
account also cannot hold billing or SSH key scopes, and `read:team` is the only team scope it can hold
([why](auth.md#getting-an-api-token)).

## Creating a token

Creating a token is a protected action, and only an interactive sign-in can do it. A
`CLOUDAFRICA_TOKEN` cannot: unset it first. Sign in with the scope on a machine with a browser. The
device sign-in cannot hold it, because a code typed on another machine is the way a phished approval
looks:

```sh
ca auth login --no-device --scope protected:tokens
```

Then create the token:

```sh
ca service-tokens create --name ci-deploy --scope read:compute --scope write:compute \
  --level operator --expires 90d
```

`--expires` is required. It takes `Nd`, `Nh` or an RFC 3339 date, and the token lasts at most 365
days. `--project` limits the token to one project, by name or id. The secret is printed once, alone on
stdout, whatever `-o` or `-q` say, and everything else goes to stderr. Capture it
straight into a secret store or a variable:

```sh
TOKEN=$(ca service-tokens create --name ci-deploy --scope read:compute \
  --level viewer --expires 90d) || exit
```

The secret cannot be read again. Store it in your CI secret store or secret manager, and run jobs with
`CLOUDAFRICA_TOKEN`. See [Scripts and CI](auth.md#scripts-and-ci).

## Putting a token on a server

A CI job takes its token from the CI secret store, which is the best place for it. A server that runs
`ca` by itself, such as a build host, can keep the token in a **token profile** instead. `ca --profile
ci vms list` then sends that token, as `CLOUDAFRICA_TOKEN` would for a token that needs no pairing. A
token profile is never refreshed, and it is refused with a plain message once the token expires. A
personal token with a `protected:` scope must be paired with `ca auth elevate`, which a profile
cannot carry: use `CLOUDAFRICA_TOKEN` for it.

The usual way is to create the token on a workstation and pipe it straight to the server. The secret
goes from `ca`'s stdout over the SSH channel into the remote `ca`'s stdin. It touches no file or
terminal on either side, and it stays out of shell history:

```sh
ca service-tokens create --name build-01 --level operator --expires 90d \
    --scope read:compute --scope write:compute \
  | ssh build-01 'ca auth login --with-token --profile ci'
```

`ca auth login --with-token` reads the token from stdin, checks it with the API, and stores it. It
never takes the secret as an argument. The same command saves a token made in the portal. It replaces
an existing profile only with `--force`, which is how a rotated token goes in. If this step fails after
`create` ran, the token exists and the piped secret is gone: revoke it with `ca service-tokens revoke <id>`
(the id is on the workstation's stderr) from a sign-in that holds `read:tokens` and `write:tokens`, and create it again.

The device sign-in cannot create a token, because it never holds `protected:tokens`, so create the token
where a browser is and send it to the headless machine this way.

To save the token on the machine that creates it, add `--save-profile`:

```sh
ca service-tokens create --name build-01 --level operator --expires 90d \
  --scope read:compute --save-profile ci
```

The secret is not printed. The profile file holds it in plain text, with the token's full level, so
use `--save-profile` only on a dedicated, single-user machine. If the file cannot be written, the secret
is printed after all, because the API will not show it again.

`ca auth status` and `ca auth list` show a token profile's type, account and expiry, never the secret.
`ca auth logout --profile ci` deletes the file. It does not revoke the token: that needs
`ca service-tokens revoke <id>` from a sign-in that holds `read:tokens` and `write:tokens` (see below). `ca service-tokens create` refuses to run under a token profile.

## Listing and revoking

A default sign-in leaves out `read:tokens` and `write:tokens`. Add them, with the create scope if you
want one sign-in for all three:

```sh
ca auth login --no-device --scope protected:tokens --scope read:tokens --scope write:tokens
```

```sh
ca service-tokens list
ca service-tokens revoke tok_4ieopygwn6
```

`list` shows each token's prefix, level, expiry and last use, never its secret, and `ca service-tokens get tok_4ieopygwn6` shows one token. Revoking stops the
token at once.

## Rotating a token

Create the new token, swap it into the job, then revoke the old one. On a server with a token profile,
the swap is `ca auth login --with-token --force --profile ci`. Do it well before the expiry:
a token stops working at its expiry with no warning.
