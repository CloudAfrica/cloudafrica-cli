# Kubernetes

> **Not yet available in production.** These commands are in `ca` but hidden from the command list and the
> reference until managed Kubernetes is offered in production.

`ca k8s list` shows your clusters, with the workers' upgrade state in the UPGRADE column. `ca k8s get` shows one cluster's versions, upgrade state and deadlines, worker targets and nodes. `ca k8s upgrade-workers` upgrades the workers; `--version v1.33.1` picks the version, and `--no-wait` and `--timeout 30m` control waiting. `ca k8s kubeconfig` prints the cluster's kubeconfig, and `--managed-vpn` prints the one that reaches the cluster over the account's Managed VPN. `ca k8s token` prints the 15-minute credential kubectl reads; the kubeconfig runs it.

## Lifecycle

`ca k8s create` orders a cluster and prints it as soon as it is reserved; the new cluster shows in `ca k8s get` in `provisioning` until it is ready. The workers join the VPC `--vpc-id` names, and each worker's size is `--worker-vcpu`, `--worker-ram-gib`, optionally `--worker-data-disk-gib`. `ca k8s scale` sets the worker count and `ca k8s resize` changes every worker's size; `--no-wait` and `--timeout` apply to both. `ca k8s grow-storage` grows every worker's data disk, all at once, or marks them as owed a restart with `--restart-after=false`; `ca k8s restart-nodes` restarts the workers owed one. `ca k8s delete` destroys the cluster, which cannot be undone.

These commands resolve a name to the cluster's id. `resize`, `grow-storage`, `restart-nodes` and `delete` are [protected actions](auth.md#protected-actions): they need `protected:compute` and a paired elevation, ask for confirmation on a terminal and need `--yes` off it.

```sh
ca k8s create --name prod --vpc-id "$(ca vpcs get web -q)" --datacenter jhb \
  --worker-count 3 --worker-vcpu 4 --worker-ram-gib 8
ca k8s scale prod --worker-count 5
ca k8s delete prod
```

## Node metrics

`ca k8s node-metrics` prints one worker's CPU (percent) or memory (bytes) series, oldest first, over
`--range 15m, 1h, 2h, 6h, 24h, 7d, 30d` (2h by default). The metric is `--metric cpu` or
`--metric memory`. A worker's id comes from `ca k8s get -o json`, whose node rows carry it; the plain
table shows names. It also shows the cluster:

```sh
ca k8s node-metrics vm_4ieopygwn6 --cluster prod --metric cpu
```

For example, upgrading the workers to a chosen version:

```sh
ca k8s upgrade-workers <id> --version v1.33.1
```

The group also answers to `kubernetes`. `upgrade-workers` is a
protected action and does not ask for confirmation. Each worker drains and
restarts in turn, so a workload with one replica is down while its node restarts. Without `--version`
it takes the newest worker target. If there is none, it says so on stderr. With `--no-wait` it then
exits 0 when the workers are CURRENT, DEADLINE or UPGRADE_AVAILABLE (worker targets never go past the
control plane's version), so a scheduled `--no-wait` run stays quiet until a target is offered. Any other
state with no target exits 1, and so does waiting (the default) unless the workers are CURRENT.
Running it again after an upgrade finishes starts the next one, if there is a newer target.

`ca k8s kubeconfig` prints the cluster's kubeconfig with its user set to run `ca k8s token`, in place of
the downloaded `sh -c curl` command, so it also works on native Windows. It holds no credential. kubectl
runs `ca k8s token` whenever it needs a token: that mints a 15-minute cluster-admin token. Only an
account owner or admin can get one, with `protected:compute`. A service account cannot. The kubeconfig
pins `CLOUDAFRICA_ENDPOINT` to the API it came from. It also pins `CLOUDAFRICA_PROFILE` to the profile that fetched it, so add `--profile <name>` to
`ca auth elevate` for a profile other than `default`. A saved API token profile cannot get a cluster
token.

With a `ca auth login` sign-in:

```sh
ca auth elevate
ca k8s kubeconfig <id> > prod.kubeconfig
KUBECONFIG=prod.kubeconfig kubectl get nodes
```

With your own API token, set `CLOUDAFRICA_TOKEN` and the `CLOUDAFRICA_ELEVATION`
[paired with it](auth.md#pairing-a-personal-token):

```sh
export CLOUDAFRICA_TOKEN=cak_...
CLOUDAFRICA_ELEVATION=$(ca auth elevate) || exit
export CLOUDAFRICA_ELEVATION
```

kubectl stops working when the [elevation window](auth.md#protected-actions) ends, even mid-session.
Run `ca auth elevate` again, with `CLOUDAFRICA_ELEVATION` still set if you use a token, and
kubectl works again.

Every flag is in `ca k8s <command> --help`.
