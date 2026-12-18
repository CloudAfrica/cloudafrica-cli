## ca memory-stores reviews reject

Reject a proposal

### Synopsis

Turns a proposal down. `ca memory-stores reviews list` shows the ids.

```
ca memory-stores reviews reject REVIEW_ID [flags]
```

### Examples

```
  ca memory-stores reviews reject <proposal-id> --memory-store team-notes
```

### Options

```
  -h, --help                  help for reject
      --memory-store string   the memory store's name or id (required)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores reviews](ca_memory-stores_reviews.md)	 - Decide the proposals in a curated memory store

