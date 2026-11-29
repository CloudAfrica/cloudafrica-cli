## ca ssh-keys list

List the token's own SSH keys

### Synopsis

Lists your own SSH keys. A service account token is refused. `ca account ssh-keys list` shows the keys on the account's VMs.

```
ca ssh-keys list [flags]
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

* [ca ssh-keys](ca_ssh-keys.md)	 - Manage SSH keys

