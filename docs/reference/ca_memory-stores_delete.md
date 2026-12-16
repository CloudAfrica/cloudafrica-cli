## ca memory-stores delete

Delete a memory store

### Synopsis

Deletes the store with every note in it, at once. Needs the account's write tier, which a read-only credential does not hold. It cannot be undone.

```
ca memory-stores delete MEMORY_STORE [flags]
```

### Examples

```
  ca memory-stores delete team-notes
```

### Options

```
  -h, --help   help for delete
  -y, --yes    do not ask for confirmation
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores](ca_memory-stores.md)	 - Manage memory stores and their notes

