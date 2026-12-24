# Compute

Virtual machines and what attaches to them, their backups, placement groups, and the catalogues a VM
is created from. Every command is in the [reference](reference/ca.md).

Some commands, `vms delete` among them, are [protected actions](auth.md#protected-actions).

## Before you create a VM

`ca datacenters list` shows the datacenters, and `ca datacenters feasibility` checks whether one can take a VM of a given size. `ca os-images list` shows the images a VM can be created from.

`ca ssh-keys create` registers a public key for VMs to use. `ca ssh-keys list` shows your keys, `ca ssh-keys update` renames one and `ca ssh-keys delete` removes one.

For example, registering the key of this machine:

```sh
ca ssh-keys create --name laptop --public-key "$(cat ~/.ssh/id_ed25519.pub)"
```

`ca account ssh-keys list` shows every key linked to a live VM of the account, whoever owns it, with the owner's
name for a member and the ids of the VMs that carry it. It needs permission to view the account's members.

A VM joins a VPC; see [Networking](networking.md).

## Virtual machines

`ca vms list` shows your VMs and `ca vms get` one of them. `ca vms create` builds a VM and waits until it is built.

`ca vms start`, `ca vms shutdown`, `ca vms reboot` and `ca vms force-stop` change its power state. Each waits for the operation; `--no-wait` returns at once and `--timeout 10m` sets how long to wait. `ca vms resize` changes its vCPU and RAM, `ca vms apply-pending-restart` restarts it to apply a pending configuration change, and `ca vms rename` renames it. `ca vms delete` deletes it, and the VM must be stopped.

`vms create` takes flags only, not `--data`. vCPU and RAM are even numbers; `--public-ip` attaches a public
IP and `--extra-disk-gib` adds a data disk (repeatable, up to 8).

For example, creating a VM:

```sh
ca vms create --name web-01 --datacenter <datacenter-slug> --image <image-id> --vpc main \
  --vcpu 2 --ram-gib 4 --boot-disk-gib 40 --ssh-key laptop --accept-terms
```

### Tags

`ca vms tags set` replaces a VM's whole tag map with the one in `--data`. A tag you leave out is removed, and
`{"tags":{}}` clears them all. `ca vms list --tag env` keeps the VMs that have the tag `env`, and
`--tag env=prod` keeps the VMs whose `env` is `prod`. Repeat `--tag` to require several tags. A comma is part
of the value, so `--tag note=a,b` is one filter.

```sh
ca vms tags set web-01 --data '{"tags":{"env":"prod","team":"web"}}'
ca vms list --tag env=prod --tag team=web
```

`ca vms create` does not set tags yet. Tag the VM with `ca vms tags set` once it is built.

## Disks, network and access

These commands take `--vm` to name the VM.

- `ca vms disks list` shows its disks and `ca vms disks create` attaches a data disk.
- `ca vms nics list` shows its network interfaces; `ca vms nics attach` and `ca vms nics detach` add and remove one.
- `ca vms public-ips list` shows its public IPs; `ca vms public-ips attach` and `ca vms public-ips detach` add and remove one.
- `ca vms private-ips list` shows its private IPs and `ca vms private-ips create` adds one.
- `ca vms ssh-keys list` shows the SSH keys it can use; `ca vms ssh-keys attach` and `ca vms ssh-keys detach` add and remove one. `detach` takes the name or id of any key on the VM, whoever owns it.
- `ca vms vips add` makes it a member of a virtual IP and `ca vms vips remove` takes it out.
- `ca vms firewall-rules list` shows its firewall rules; `ca vms firewall-rules create`, `ca vms firewall-rules update` and `ca vms firewall-rules delete` change them. See [Firewall rules](networking.md#firewall-rules).

For example, the disks of one VM:

```sh
ca vms disks list --vm web-01
```

```text
ID              POSITION  SIZE GIB  INTERFACE  BOOT
dsk_gmxfmkoyan  0         10        scsi       yes
dsk_ecdqmbrtfq  1         24        scsi       no
dsk_vxmqjv7x5p  2         20        scsi       no
```

## Backups

The `vms backups` commands name a backup by its start time, RFC 3339 or epoch seconds. `vms restore` takes
epoch seconds only.

- `ca vms backups list` shows a VM's backups and `ca vms backups create` takes one now.
- `ca vms backups delete` permanently deletes one backup, and `ca vms backups set-protection` protects or releases one.
- `ca vms backups restore-sites list` shows the datacenters a backup can be restored to as a new VM, and `ca vms backups restore-to-new-vm` does the restore.
- `ca vms restore` restores the VM itself from one of its backups.
- `ca vms backup-policy get` shows a VM's backup policy; `ca vms backup-policy set` and `ca vms backup-policy delete` change it, and `ca vms backup-policy preview-rotation` shows what a retention set would delete.
- `ca backup-policies list` shows the backup policy of every live VM, `ca backup-windows list` the backup window catalogue, and `ca account backup-retention` how long a deleted VM's newest backup is kept.

### Backup policy

A policy says when a VM is backed up and what is kept. `--cadence-kind` is `daily`, `weekly` or `monthly`. `--cadence-day` is the day of the week (1 to 7) for weekly, and the day of the month (1 to 28, or -1 for the last day) for monthly. `--window-preference` is `overnight`, `morning`, `afternoon` or `evening`; `ca backup-windows list` shows the four windows as they are set now. `--paused` starts the policy paused.

What is kept is either a catalogue plan, with `--plan-id`, or your own retention. Retention has no flag, so it goes in `-d`, for example `-d '{"retention": {"keepWeekly": 8}}'` to keep 8 weekly backups. Give a plan or a cadence with retention, not both.

`ca vms backup-policy set` replaces the whole policy: a retention tier you leave out is dropped, not kept. It is refused for a VM that another scheduler already backs up. Before you shorten retention, send the new policy to `ca vms backup-policy preview-rotation`: it changes nothing and shows what the next rotation would delete. A protected backup (`ca vms backups set-protection --protected`) is never deleted by rotation.

`ca vms backup-policy delete` stops future backups and keeps the existing ones. `ca account backup-retention` is a live value: `0` means the newest backup of a deleted VM goes at the next sweep.

For example, a VM's policy:

```sh
ca vms backup-policy get --vm web-01
```

```text
PLAN       CADENCE  DAY  WINDOW   PAUSED  LAST RUN
Long-term  daily         evening  no      2026-11-30 23:15 SAST
```

### Taking, deleting and restoring a backup

`ca vms backups create` takes a backup now, in addition to the policy and not instead of it. `--mode` is what the guest does meanwhile: `snapshot` (no downtime), `suspend` or `stop`. `--compress` is `zstd`, `lzo`, `gzip` or `none`, and `--notes` is a one-line note of at most 120 characters.

`ca vms backups delete` is permanent. A restore needs the backup's start time, which `ca vms backups list` shows (newest first). Deleting a backup, deleting a policy and restoring all need `protected:backup`.

- `ca vms restore` puts the VM back to a backup and overwrites everything written since.
- `ca vms backups restore-to-new-vm` leaves the VM as it is and makes a new, billable VM from the backup. It needs `--name`, `--datacenter-slug` (from `ca vms backups restore-sites list`) and `--terms-accepted`. Without `--vpc-resource-id` the new VM is public-only and needs `--public-ip`. It also needs `write:compute`, and `protected:network` with `--public-ip`. An empty `restore-sites list` means the backup cannot be restored to a new VM.

For example, a VM's backups, newest first:

```sh
ca vms backups list --vm web-01
```

```text
STARTED                SIZE      DURATION S  PROTECTED  ORIGIN     DESCRIPTION
2026-11-30 23:15 SAST  54.0 GiB  11          no         automated  Scheduled · Long-term · Every day at 23:15
2026-11-29 23:15 SAST  54.0 GiB  11          no         automated  Scheduled · Long-term · Every day at 23:15
2026-11-28 23:15 SAST  54.0 GiB  11          no         automated  Scheduled · Long-term · Every day at 23:15
```

## Placement groups

`ca placement-groups list` shows the placement groups and `ca placement-groups get` one of them. `ca placement-groups create` makes one and `ca placement-groups delete` removes it. `ca placement-groups members add` puts a VM in a group and `ca placement-groups members remove` takes it out.

A group has a strategy: `spread` keeps its VMs on different hosts, and `gather` keeps them together. `create` needs `--name`, `--strategy` and `--datacenter-id`, the datacenter's slug from `ca datacenters list`.

A group only constrains where a VM is placed next. Adding a running VM does not move it, and removing a VM or deleting the group leaves every VM where it is. Adding a VM that is already in the group changes nothing. A VM in another group is refused, and so is a group at its member limit.

For example, the placement groups of an account:

```sh
ca placement-groups list
```

```text
ID             NAME       STRATEGY  DATACENTER  HEALTH     MEMBERS  MAX
pg_ogiqt8a9ub  b4-retest  spread    teraco-jb1  violated   3        10
pg_g92ue5329e  christest  spread    teraco-jb1  satisfied  2        10
```
