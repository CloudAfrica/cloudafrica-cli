# Networking

VPCs and what belongs to them: reserved public IPs, virtual IPs (VIPs) and their firewall rules. A VM's
own interfaces, IPs and firewall rules are under [Compute](compute.md). Every command is in the
[reference](reference/ca.md).

Some commands, `vpcs delete` among them, are [protected actions](auth.md#protected-actions).

## VPCs

`ca vpcs list` shows your VPCs and `ca vpcs get` one of them. `ca vpcs create` makes a VPC, `ca vpcs update` renames it and `ca vpcs delete` removes it. `ca vpcs firewall-rules list` shows the firewall rules that apply to it.

For example, creating a VPC:

```sh
ca vpcs create --name web
```

## Reserved public IPs

`ca vpcs reserved-ips list` shows the reserved public IPs, `ca vpcs reserved-ips create` reserves one and `ca vpcs reserved-ips delete` releases one. Each takes `--vpc`.

For example, listing a VPC's reserved IPs:

```sh
ca vpcs reserved-ips list --vpc web
```

`ca vms create --reserved-ip` builds a VM onto a reserved IP.

## Virtual IPs

- `ca vips list` shows every VIP in the account.
- `ca vips create` reserves a VIP in a VPC and `ca vips delete` releases it. Both take `--vpc`.
- `ca vips public-ip attach` gives a VIP a public IP and `ca vips public-ip detach` takes it off. Both take `--vpc` and `--vip`.
- `ca vips firewall-rules list` shows a VIP's firewall rules; `ca vips firewall-rules create`, `ca vips firewall-rules update` and `ca vips firewall-rules delete` change them. All take `--vpc` and `--vip`.
- `ca vms vips add` makes a VM a member of a VIP and `ca vms vips remove` takes it out.

For example, the firewall rules of one VIP:

```sh
ca vips firewall-rules list --vpc web --vip lb1
```

## Every address

`ca ips list` shows every IP address the account holds.

```sh
ca ips list
```
