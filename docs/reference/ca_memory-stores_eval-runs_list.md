## ca memory-stores eval-runs list

List a store's quality eval runs

### Synopsis

Lists a store's finished quality eval runs, newest first, as figures: how often recall returned the note each test question was written from. You must be a store admin signed in as a person.

```
ca memory-stores eval-runs list [flags]
```

### Examples

```
  ca memory-stores eval-runs list --memory-store team-notes
```

### Options

```
  -h, --help                  help for list
      --max-runs int          the most runs to return (30 when left out, 1 to 30)
      --memory-store string   the memory store's name or id (required)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores eval-runs](ca_memory-stores_eval-runs.md)	 - Read the quality eval runs of a memory store

