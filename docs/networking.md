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
- `ca vips firewall-rules list` shows a VIP's firewall rules; `ca vips firewall-rules create` and `ca vips firewall-rules delete` add and remove them, and `ca vips firewall-rules update` sets a rule's description. All take `--vpc` and `--vip`. See [Firewall rules](#firewall-rules).
- `ca vms vips add` makes a VM a member of a VIP and `ca vms vips remove` takes it out.

For example, the firewall rules of one VIP:

```sh
ca vips firewall-rules list --vpc web --vip lb1
```

## Firewall rules

A firewall rule lets traffic through to a VM or to a VIP's public IP. It has a protocol (`tcp`, `udp` or `icmp`), a source (an IPv4 address, a CIDR network or `any`), an optional port range and an optional description. `--from-port` and `--to-port` give the range; leave both off for a rule with no port restriction. `list` also shows each rule's direction (`in` or `out`), action (`accept`, `drop` or `reject`) and status. Rules the platform manages (`isSystem` in the JSON output) are not yours to change.

- `ca vms firewall-rules list --vm NAME` shows the rules that apply to a VM, and `ca vpcs firewall-rules list --vpc NAME` the rules that apply to a VPC. A VPC's rules are read-only here.
- `ca vms firewall-rules create` adds a rule. It needs `--protocol` and `--source`. A VM at its rule limit is refused.
- `ca vms firewall-rules update RULE_ID` replaces a rule, so it takes `--protocol` and `--source` again, whatever you are not changing.
- `ca vms firewall-rules delete RULE_ID` removes a rule, and asks first unless you pass `--yes`.
- A VIP's rules are the ones addressed to its public IP that name no VM. `create` and `delete` need `write:network`, and `ca vips firewall-rules update RULE_ID` only sets the description (`--description ""` clears it).

Each change waits for the operation to finish; `--no-wait` prints it and returns.

For example, a VM's rules, with one you added after the two the platform manages:

```sh
ca vms firewall-rules list --vm web-01
```

```text
ID             DIRECTION  ACTION  PROTOCOL  SOURCE          FROM PORT  TO PORT  STATUS  DESCRIPTION
fw_sbdni9yqpt  OUT        REJECT  TCP                       25         25       active  platform-managed
fw_kipcsbf3u9  IN         ACCEPT  ICMP                                          active  platform-managed
fw_7j6d4y5eu3  IN         ACCEPT  TCP       203.0.113.0/24  22         22       active  office SSH
```

## Every address

`ca ips list` shows every IP address the account holds.

```sh
ca ips list
```

```text
ADDRESS        KIND     OWNER             OWNER KIND  VPC          PRIMARY
198.51.100.17  public   carl-test         vm                       no
198.51.100.11  public   curl-test-II      vm                       no
198.51.100.16  public   fip-e2e-fwnat     vip                      no
203.0.113.10   public   globex-web-01     vm                       no
```
