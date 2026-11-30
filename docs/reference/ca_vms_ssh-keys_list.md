## ca vms ssh-keys list

List the SSH keys linked to a virtual machine

### Synopsis

Lists every SSH key linked to the VM, whoever owns it. `ca account ssh-keys list` shows the keys across the account's VMs, with their owners.

```
ca vms ssh-keys list [flags]
```

### Options

```
      --cursor string   with --limit, the page to fetch (the previous page's nextCursor)
  -h, --help            help for list
      --limit int       fetch one page of at most this many rows (the route's cap applies) and print it as returned
      --vm string       the vm id or name (required)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca vms ssh-keys](ca_vms_ssh-keys.md)	 - Manage the SSH keys on a VM

