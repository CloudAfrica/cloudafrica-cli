# Scripting with ca

`ca` behaves the same in a script as at a terminal, with three differences: it prints JSON instead of
a table, it prints no progress, and it asks no questions. A delete or protected action that would ask
at a terminal needs `--yes` off one. The [conventions](conventions.md) and the
[exit codes](conventions.md#exit-codes) apply throughout. The examples are for bash.

## Ids and fields

`-q` prints ids only, one per line (for `bucket-keys create` and `reveal-secret`, the secret key
instead; `service-tokens create` ignores `-q` and `-o` and always prints just the secret). A name works for most resources, so a script rarely needs their ids, but a flag ending in
`-resource-id` does:

```sh
vpc=$(ca vpcs get main -q)
```

For any other field, read the JSON with `jq`. A VM's public IP, for example:

```sh
ca vms get web-01 -o json | jq -r .publicIp
```

A list prints every page as one JSON array:

```sh
ca vms list -o json | jq -r '.[] | select(.status == "running") | .name'
```

## Acting on many resources

Read the list first, then loop over it. This shuts down every running VM whose name starts with
`ci-`, and stops at the first failure, including a failure to list:

```bash
vms=$(ca vms list -o json) || exit
ids=$(jq -r '.[] | select(.status == "running" and (.name | startswith("ci-"))) | .id' <<<"$vms") || exit
for id in $ids; do
  ca vms shutdown "$id" || exit
done
```

Each step goes into a variable with `|| exit`, because a pipe or `< <(...)` hides the exit code of
the command feeding it. The loop passes ids rather than names. An id reaches the API as given, while
each name is looked up in the VM list again, and a name two VMs share is refused.

## Checking that a resource exists

Count the matches in the list, and create the resource only when there are none:

```bash
vpcs=$(ca vpcs list -o json) || exit
n=$(jq '[.[] | select(.name == "main")] | length' <<<"$vpcs") || exit
if [ "$n" -eq 0 ]; then
  ca vpcs create --name main >/dev/null || exit
fi
```

Do not branch on the exit code of `ca vpcs get main` instead. A name that matches nothing exits 2, but
so does a name that matches several VPCs, and so does a mistyped flag.

## Waiting

A command that starts an operation waits for it and exits 1 if it fails, so `set -e` or `|| exit`
stops the script at the first failure. With `-q`, a create prints the new resource's id once it is
done:

```sh
vm=$(ca vms create --name web-01 --datacenter <datacenter-slug> --image <image-id> --vpc main \
    --vcpu 2 --ram-gib 4 --boot-disk-gib 40 --ssh-key laptop --public-ip --accept-terms -q) || exit
```

When it returns, the VM is built and the public IP can be read:

```sh
details=$(ca vms get "$vm" -o json) || exit
ip=$(jq -er .publicIp <<<"$details") || exit
ssh <user>@"$ip"
```

`--timeout` sets how long to wait. Running out of time exits 3 and leaves the operation running. To
run several operations at once, pass `--no-wait`, which prints the operation id with `-q`. Then wait
for each:

```bash
ops=()
for vm in web-01 web-02 web-03; do
  op=$(ca vms reboot "$vm" --no-wait -q) || exit
  ops+=("$op")
done
for op in "${ops[@]}"; do
  ca operations wait "$op" || exit
done
```

## Handling exit codes

Without `set -e`, a script can act on each [exit code](conventions.md#exit-codes):

```bash
ca vms start web-01 --timeout 5m
case $? in
  0) ;;
  3) echo "web-01 is still starting; check it with: ca vms get web-01" >&2 ;;
  4) echo "not signed in: run ca auth login, or set CLOUDAFRICA_TOKEN" >&2; exit 4 ;;
  5) echo "protected action refused: pair the token, or check its scopes" >&2; exit 5 ;;
  *) exit 1 ;;
esac
```

## Request bodies

`-d @-` reads the JSON body from stdin, so `jq` can build it from shell variables and quote them
correctly:

```sh
jq -n --arg name web --arg desc "built by $USER" '{name: $name, description: $desc}' |
  ca vpcs create -d @-
```

`-d @file.json` reads it from a file. Flags given with `-d` override its fields. `vms create` takes
flags only.

## Secrets

`bucket-keys create` prints the secret key with the new key. `ca bucket-keys reveal-secret` shows it
again, except to a service account token. Keep the whole answer, because the access key is in it too:

```bash
bucket=$(ca buckets get logs-7f3a -q) || exit
created=$(ca bucket-keys create --name ci-uploads --access-type full \
    --bucket-resource-id "$bucket" --yes -o json) || exit
AWS_ACCESS_KEY_ID=$(jq -er .key.accessKey <<<"$created") || exit
AWS_SECRET_ACCESS_KEY=$(jq -er .secretKey <<<"$created") || exit
export AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY
```

Put each value in a variable first, with `|| exit`. Written inline as `"$(ca ...)"` inside another
command, a failed lookup leaves the flag empty and the outer command runs anyway. `export X=$(...)`
hides the exit code the same way, so assign first and export after.

A download URL from `ca buckets objects download-url` works for about a minute with no other
credentials, so fetch it straight away:

```sh
url=$(ca buckets objects download-url logs-7f3a --key reports/q3.pdf --yes -q) &&
  curl -fsS -o q3.pdf "$url"
```

[Object storage](object-storage.md) has the upload example.

## Paging by hand

A list follows every page by default. To fetch one page at a time, pass `--limit`. The answer is the
API's page, with the rows in `data` and the next page's cursor in `nextCursor`:

```bash
cursor=
while :; do
  page=$(ca vms list --limit 50 ${cursor:+--cursor "$cursor"} -o json) || exit
  jq -r '.data[].name' <<<"$page" || exit
  cursor=$(jq -r '.nextCursor // empty' <<<"$page") || exit
  [ -n "$cursor" ] || break
done
```

## Retrying

Only run a write again once you know the first one failed. When `ca` exits without an answer from the
API (after a timeout or a dropped connection, say), the write may still have happened, and running it
again can do it twice. Check first: `ca vms get web-01` after a create, `ca bucket-keys list` after
`bucket-keys create`, or `ca operations get` with the operation id.

## In CI

A pipeline signs in with `CLOUDAFRICA_TOKEN`, an API token from the portal, which overrides any
profile (except for `ca channel` and `ca memory-stores` commands, which refuse it). A token without `protected:` scopes needs no pairing and works until it expires. For protected
actions such as `vms delete`, use a service account with the `protected:` scope, which needs no
pairing either, or pair a personal token before each run with `ca auth elevate`.
[Scripts and CI](auth.md#scripts-and-ci) has the steps.

A GitHub Actions job that installs a fixed release of `ca` and tears down a VM:

```yaml
jobs:
  teardown:
    runs-on: ubuntu-latest
    env:
      CLOUDAFRICA_TOKEN: ${{ secrets.CLOUDAFRICA_TOKEN }}
    steps:
      - name: Install ca
        run: |
          set -o pipefail
          curl -fsSL https://github.com/CloudAfrica/cloudafrica-cli/releases/latest/download/install.sh |
            CA_VERSION=v0.13.1 CA_INSTALL_DIR="$HOME/.local/bin" sh
          echo "$HOME/.local/bin" >> "$GITHUB_PATH"
      - name: Delete the VM
        run: ca vms delete web-01 --yes
```

Exit code 5 means the token is not paired, or lacks the scope: pair it again, and check the token's
scopes if that does not help. The [exit codes](conventions.md#exit-codes) list the rest.
