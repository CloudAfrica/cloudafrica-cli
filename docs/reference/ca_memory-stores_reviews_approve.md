## ca memory-stores reviews approve

Approve a proposal

### Synopsis

Accepts a proposal, so that what it proposes takes effect. `ca memory-stores reviews list` shows the ids.

```
ca memory-stores reviews approve REVIEW_ID [flags]
```

### Examples

```
  ca memory-stores reviews approve <proposal-id> --memory-store team-notes
```

### Options

```
  -h, --help                  help for approve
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

