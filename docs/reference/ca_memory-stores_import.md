## ca memory-stores import

Import notes into a store

### Synopsis

Loads NDJSON notes, one per line, in the shape `ca memory-stores export` writes; only content is needed. The body is at most 8 MiB. owner and createdAt are kept when given, and a note for another owner needs a store admin. All lines are stored or none, and a refused line is named by its number. Notes are stored as new notes, so importing a file twice stores it twice. Needs the account's write tier.

```
ca memory-stores import MEMORY_STORE [flags]
```

### Examples

```
  ca memory-stores import team-notes -d @notes.ndjson
```

### Options

```
  -d, --data string   the NDJSON notes: @file, @- (stdin) or a literal (required)
  -h, --help          help for import
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores](ca_memory-stores.md)	 - Manage memory stores and their notes

