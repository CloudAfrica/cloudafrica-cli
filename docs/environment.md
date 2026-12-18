# Environment variables

## `ca`

| Variable | Effect |
|---|---|
| `CLOUDAFRICA_TOKEN` | An API token from the portal, personal or service account. Overrides any profile, except that `ca channel` and `ca memory-stores` commands refuse it; see [Scripts and CI](auth.md#scripts-and-ci). |
| `CLOUDAFRICA_ELEVATION` | The pairing secret `ca auth elevate` prints, sent with every request so a personal token may use protected actions. A service account does not need it. |
| `CLOUDAFRICA_PROFILE` | The profile to use when `--profile` is not given (default `default`). `ca channel` and `ca memory-stores` commands use [the profile the repo is set to](ai-agents.md#which-account-a-repo-uses). |
| `CLOUDAFRICA_ENDPOINT` | Another API endpoint; https, or http to a loopback address. A profile works only against the endpoint it signed in to. |

## The install scripts

| Variable | Effect |
|---|---|
| `CA_VERSION` | The release tag to install, such as `v0.7.0`; default the latest. Rerun with it to go back to an earlier release. |
| `CA_INSTALL_DIR` | Where to install. `install.sh` defaults to `/usr/local/bin` when writable, else `~/.local/bin`; `install.ps1` to `%LOCALAPPDATA%\Programs\cloudafrica`, which it adds to your user `PATH`. |
