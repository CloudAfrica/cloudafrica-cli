# Signing in and protected actions

## Which credential to use

| You are | Use |
|---|---|
| Working at a terminal | `ca auth login` |
| A script that reads and changes resources | An [API token](#getting-an-api-token) with no `protected:` scopes. It needs no pairing. |
| An unattended job that runs protected actions, such as deletes | A [service account](#which-tokens-need-pairing) with the `protected:` scopes it needs |
| A person running protected actions from a script | A personal token, [paired](#pairing-a-personal-token) with `ca auth elevate` |

## Signing in

`ca auth login` signs in. It opens the browser, or prints a code on a machine without one. With one
account, that is all: the sign-in is for that account. These flags change it:

- `--device` always uses a code. It cannot carry `protected:tokens`.
- `--scope` also requests a scope that login does not ask for by default, such as `write:billing`.
- `--profile` signs in under another profile.
- `--only-scope` signs in with exactly the scopes you name and no others, in a profile of its own: [A sign-in limited to named scopes](#a-sign-in-limited-to-named-scopes).

`ca auth status` shows the selected profile's sign-in or API token, `ca auth list` lists your profiles, and `ca auth logout` revokes the selected profile's session and deletes the profile. A profile that holds an API token is deleted but not revoked: [Putting a token on a server](automation.md#putting-a-token-on-a-server).

Sign-ins are stored per profile in the user config directory (`~/.config/cloudafrica/<profile>.json`
on Linux), mode 0600. Pick a profile with `--profile`, else `CLOUDAFRICA_PROFILE`, else `default`.

A sign-in asks for every `read:` and `write:` scope `ca` uses except `write:billing`, `read:tokens` and
`write:tokens`, and for `protected:compute`, `protected:network`, `protected:backup` and
`protected:s3`. Ask for `protected:team`, `protected:billing`, `write:billing` or the `tokens` scopes
with `--scope`. `protected:tokens` needs `--no-device`: a device sign-in cannot hold it. A scope for a
feature your account does not have is not offered on the approval page.

Scopes added with `--scope` are kept, and requested again by every later `ca auth login` on that
profile. A command that needs a scope the sign-in lacks says which, and how to add it.

### A sign-in limited to named scopes

`ca auth login --profile memory --only-scope read:ai-platform --only-scope write:ai-platform` asks for
those scopes and nothing else: not the defaults, and no `protected:` scope unless you name one. Use it for a credential
that a tool holds and that should reach one area only.

- The limit is kept. Every later `ca auth login` on that profile asks for the same scopes, and a
  command that needs another scope fails with the missing scope named, and a hint to use another profile or change the set, instead of offering to sign in
  again for it.
- `--only-scope` again on that profile replaces the set. `--scope` on it is refused.
- `--only-scope` on a profile that is already a full sign-in is refused: it would narrow the profile
  you use every day. Pick a new `--profile` name.
- `ca auth status` shows the limit.

### Printing the header for another tool

`ca auth header` prints `{"Authorization":"Bearer <token>"}` and nothing else on stdout, for a tool
that runs a command to get its request headers, such as Claude Code's `headersHelper`:

```sh
ca auth header --profile memory
```

It refreshes a token that is about to expire, as every command does. It never prompts and never opens
a browser. When the session has ended it prints nothing on stdout, names `ca auth login --profile
memory` on stderr and exits 4. With `CLOUDAFRICA_TOKEN` set it prints that token, and a profile that
holds an API token prints the stored one until it expires. The header is a bearer credential: keep it
out of logs and files.

### Several accounts

One profile holds one account. When you belong to several, the sign-in is for the account open in the
portal in the browser that approves it. With a code, that is the browser you enter the code in, on
whichever machine that is. With no portal session in that browser, the sign-in goes to another of your
accounts or is refused. So open the account in the portal in that browser first, then sign in under
its own profile:

```sh
ca auth login --profile globex
```

The consent page names the account before you press Allow. If it is the wrong one, press Deny. If you
already allowed it, run `ca auth logout --profile globex` and sign in again.

`--account` names the account by id instead, and moves a signed-in profile to it. Without it, a later
`ca auth login` on the same profile and endpoint stays in the account that profile is signed in to. If
the session comes back for another account than the one named, `ca` saves nothing and exits 4.

### Signing in from another machine

With `--device`, `ca` prints a portal URL and a code. Open the URL in a browser on any machine, enter
the code, and approve; `ca` waits until you do or the code expires. `ca` opens no browser itself.

`ca` picks this flow without the flag in an SSH session (`SSH_CONNECTION` or `SSH_TTY` set), and on
Linux and BSD when neither `DISPLAY` nor `WAYLAND_DISPLAY` is set. `--no-device` keeps the browser on
this machine instead. Against a server without the device flow, `--device` fails, and the automatic
choice falls back to the browser with a note.

Only continue if you started the sign-in yourself, on a machine you control: approving someone else's
code signs them in as you. If the server cancels the sign-in because the code was used twice, run
`ca auth login` again.

## Protected actions

A protected action, such as `vms delete`, runs only for a sign-in or API token that is **paired**: a
person allowed protected actions for it in the portal, as below. Its help says which `protected:`
scope it needs. A pairing lasts for the **elevation window**, an hour by default, counted from when it was
approved. CloudAfrica can change the window for everyone. After it ends, pair again. A protected command that is refused as not paired exits 5 and prints the remedy.

Approving a sign-in that asks for a `protected:` scope, on the consent page, pairs it; signing out of
the portal does not end the pairing. Connected apps → "Allow protected actions" in the portal pairs a
sign-in without signing in again. Choose Write or lower on the consent page to leave protected actions
off. When a protected command is refused at a terminal, `ca` offers to sign in again.

`ca auth elevate` on a sign-in checks whether it is already paired and, if not, signs in again so that
approving a `protected:` scope pairs it, then checks. With `CLOUDAFRICA_TOKEN` it pairs the token instead, as below.

## Scripts and CI

A script or pipeline uses an API token instead of `ca auth login`. Put it in `CLOUDAFRICA_TOKEN`, which
overrides any profile (`ca channel` and `ca memory-stores` commands are the exception: they use
[the account the repo is set to](ai-agents.md#which-account-a-repo-uses)). To create a service token from the command line, or to keep one in a profile on a
server (`ca auth login --with-token`), see [Automation with service tokens](automation.md):

```sh
export CLOUDAFRICA_TOKEN=cak_...
ca vms list
```

### Getting an API token

Create one in the portal under **Developer → API Tokens → New API Token**. The portal asks for a second
factor first. Then choose:

- **Type.** A **personal token** acts as you, and loses its reach into the account when your access is
  removed. A **service account** acts as itself and outlives whoever created it. Only an account
  administrator can create one.
- **Expiry.** 30 days, 90 days (the default), 1 year or Never. The token stops working at its expiry
  or when it is revoked, whichever is first. Removing a person from the account revokes their personal
  tokens for it.
- **Scopes.** The commands the token may run. Each command's help names the scope it needs. Pick the
  `read:` and `write:` scopes the job needs, and a `protected:` scope only if it runs protected actions.

The secret is shown once. Store it in your secret manager or as a masked CI variable.

A service account is created with **no access**. In the token list, open it and choose **Manage
access**: Viewer reads, Operator also starts, stops and reboots VMs, and Admin also changes and deletes
resources. Granting Admin asks for a second factor. A service account cannot hold billing or SSH key
scopes, because those commands act for a person. Of the team scopes it can hold only `read:team`, which
lists the open teams (`ca teams list`) but no members.

### Which tokens need pairing

A token with only `read:` and `write:` scopes needs nothing more. It works from creation until it
expires, with no `ca auth elevate` and no elevation window. This is the token to use for a long-running
job.

A protected action, such as `vms delete`, also needs the `protected:` scope it names. Then:

- A **service account** with the scope runs it without pairing. Its access level still applies: delete
  needs Admin.
- A **personal token** with the scope must also be paired by you before each run, and the pairing
  lasts only for the elevation window, as below.

So a job that runs protected actions unattended uses a service account. Give it only the `protected:`
scopes the job needs.

### Pairing a personal token

A person pairs the token before the run:

```sh
export CLOUDAFRICA_TOKEN=cak_...
CLOUDAFRICA_ELEVATION=$(ca auth elevate) || exit
export CLOUDAFRICA_ELEVATION
./teardown.sh
```

Keep the assignment on its own line. `eval "$(ca auth elevate)"` and
`export CLOUDAFRICA_ELEVATION=$(ca auth elevate)` both return 0 when `ca auth elevate` fails, so the
`|| exit` would never fire. In PowerShell, check the exit code yourself:

```powershell
$env:CLOUDAFRICA_ELEVATION = ca auth elevate
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
```

In CI, store the printed value as a masked variable alongside the token. Running `ca auth elevate`
without capturing it prints the secret to the terminal, where it stays in the scrollback.

`ca auth elevate` opens a portal page where the person steps up and confirms the code; it then prints
only the pairing secret on stdout, which `ca` sends with every request while `CLOUDAFRICA_ELEVATION`
is set. The pairing lasts for the elevation window. Run `ca auth elevate` again with the variable
still set to pair the same value. The secret is useless without the token, but treat it as one: do not log it or commit it.

## Another endpoint

`CLOUDAFRICA_ENDPOINT` selects another API endpoint, which must be https (plain http only to a loopback
address); a profile can only be used against the endpoint it signed in to.
