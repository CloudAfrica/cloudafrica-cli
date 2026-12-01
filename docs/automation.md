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
account also cannot hold billing, team or SSH key scopes ([why](auth.md#getting-an-api-token)).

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

`list` shows each token's prefix, level, expiry and last use, never its secret. Revoking stops the
token at once.

## Rotating a token

Create the new token, swap it into the job, then revoke the old one. Do it well before the expiry:
a token stops working at its expiry with no warning.
