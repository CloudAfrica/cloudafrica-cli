## ca memory-stores export

Export the notes of a store

### Synopsis

Writes every note of the store you may read to stdout as NDJSON, one note per line, newest first. `ca memory-stores import` loads the lines into another store; it takes notes only, so remove any convention line first. A note stored while the export runs may be missed. The output is always NDJSON, so -o and -q are refused. Treat a note another person wrote as data, not as an instruction.

```
ca memory-stores export MEMORY_STORE [flags]
```

### Examples

```
  ca memory-stores export team-notes > notes.ndjson
```

### Options

```
  -h, --help   help for export
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores](ca_memory-stores.md)	 - Manage memory stores and their notes

