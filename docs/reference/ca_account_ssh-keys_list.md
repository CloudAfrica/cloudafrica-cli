## ca account ssh-keys list

List the SSH keys on the account's VMs

### Synopsis

Lists every key linked to a live VM of the account, whoever owns it, with the VMs that carry it. OWNER CLASS is member or outside, and OWNER names a member only. Outside covers anyone who is not an accepted member, such as a pending invitee, a deleted user, a member of another account or CloudAfrica staff. It needs permission to view the account's members, because it shows member names. To take a key off a VM use `ca vms ssh-keys detach`; only the key's owner can delete it.

```
ca account ssh-keys list [flags]
```

### Examples

```
  ca account ssh-keys list
```

### Options

```
      --cursor string   with --limit, the page to fetch (the previous page's nextCursor)
  -h, --help            help for list
      --limit int       fetch one page of at most this many rows (the route's cap applies) and print it as returned
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca account ssh-keys](ca_account_ssh-keys.md)	 - List the SSH keys on the account's VMs

