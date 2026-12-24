# cloudafrica-cli

`ca` — the CloudAfrica command-line interface: the CloudAfrica API from a terminal or a script.

## Install

### macOS and Linux

With Homebrew:

```sh
brew install cloudafrica/tap/ca
```

Without Homebrew, use the install script:

```sh
curl -fsSL https://github.com/CloudAfrica/cloudafrica-cli/releases/latest/download/install.sh | sh
```

### Windows

With Scoop:

```powershell
scoop bucket add cloudafrica https://github.com/CloudAfrica/scoop-bucket
scoop install ca
```

Without Scoop, run the install script in PowerShell:

```powershell
irm https://github.com/CloudAfrica/cloudafrica-cli/releases/latest/download/install.ps1 | iex
```

### Check the install

Run `ca version` to check it worked.

### Install script options

Both scripts take these settings:

- `CA_VERSION`: the release tag to install.
- `CA_INSTALL_DIR`: where to install. `install.ps1` defaults to `%LOCALAPPDATA%\Programs\cloudafrica` and adds that directory to your user `PATH`.

Each install also installs `cloudafrica`, the same binary, for when `ca` is taken on your machine. If `ca` in the install directory is another program, the scripts leave it and install only `cloudafrica`.

### Download a release

Release archives are on the [releases page](https://github.com/CloudAfrica/cloudafrica-cli/releases)
(macOS and Linux as `.tar.gz`, Windows as `.zip`, each for `amd64` and `arm64`), with a `SHA256SUMS` file
to check them against. The checksum file is signed with cosign:

```sh
cosign verify-blob cloudafrica-cli_<version>_SHA256SUMS \
  --bundle cloudafrica-cli_<version>_SHA256SUMS.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/CloudAfrica/cloudafrica-cli/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## Update

`ca update` installs the latest release of a `ca` that came from `install.sh` or `install.ps1`: it downloads the release, checks it against `SHA256SUMS` and replaces the program. `ca update --check` only reports whether a newer release exists. A `ca` from Homebrew or Scoop is updated with that tool instead: `brew upgrade ca` for Homebrew, `scoop update ca` for Scoop.

For example, checking for a newer release:

```sh
ca update --check
```

`ca update` on a Homebrew or Scoop install changes nothing and names that command instead. It checks the
download against the release's `SHA256SUMS`, the same check the install scripts make; it does not verify the
cosign signature. To go back to an earlier release, rerun the install script with `CA_VERSION`.

## Quick start

You need a CloudAfrica account: `ca auth login` signs in with it. This one is a walkthrough: run the commands in order, each after the one before it. Elsewhere in these docs, commands are described one by one.

```sh
ca auth login
ca datacenters list
ca os-images list
ca vpcs create --name main
ca ssh-keys create --name laptop --public-key "$(cat ~/.ssh/id_ed25519.pub)"
ca vms create --name web-01 --datacenter <datacenter-slug> --image <image-id> --vpc main \
  --vcpu 2 --ram-gib 4 --boot-disk-gib 40 --ssh-key laptop --public-ip --accept-terms
ca vms public-ips list --vm web-01
```

`vms create` waits until the VM is built. When you are done, shut it down and delete it. Deleting is a
[protected action](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/auth.md#protected-actions), so approve the protected scopes when you sign in (`ca auth login`):

```sh
ca vms shutdown web-01
ca vms delete web-01
```

## Shell completion

Pick the command for the shell you use. `ca completion bash`, `ca completion zsh`, `ca completion fish` and `ca completion powershell` each print the completion script for that shell, and you load it as shown below. bash needs the bash-completion package.

For example, in bash:

```sh
source <(ca completion bash)
```

In zsh, `source <(ca completion zsh)`; in fish, `ca completion fish | source`; in PowerShell, `ca completion powershell | Out-String | Invoke-Expression`.

`ca completion <shell> --help` shows how to load it in every new session.

## Documentation

- [Signing in and protected actions](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/auth.md), including scripts and CI
- [Automation with service tokens](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/automation.md): tokens for scripts and CI
- [Conventions](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/conventions.md): names or ids, waiting, confirmation, output, exit codes
- [Environment variables](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/environment.md)
- [Scripting with ca](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/scripting.md): JSON and ids, waiting, retrying, CI
- Commands by domain:
  - [Compute](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/compute.md): VMs, disks, backups, placement groups, SSH keys, images
  - [Networking](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/networking.md): VPCs, reserved IPs, VIPs, firewall rules
  - [Object storage](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/object-storage.md): buckets, objects and access keys
  - [Account, members, teams and billing](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/account.md)
  - [Support](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/support.md)
  - [Agent channel and memory stores](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/ai-agents.md)
- [Command reference](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/docs/reference/ca.md): every command and flag, generated from `ca` itself

## Help and contributing

For a bug in `ca`, a documentation problem or a feature request, [open an issue](https://github.com/CloudAfrica/cloudafrica-cli/issues/new/choose). For your account, a VM or a bill, write to support@cloudafrica.net or use https://support.cloudafrica.net. For a security problem, see [SECURITY.md](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/SECURITY.md). To change the code, read [CONTRIBUTING.md](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/CONTRIBUTING.md).

Licensed under the Apache License, Version 2.0. See [LICENSE](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/LICENSE).
