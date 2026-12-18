## ca memory-stores records confirm

Confirm a note is still true

### Synopsis

Records that a note is still true, and changes nothing else. A note is confirmed by its owner, a convention by a store admin signed in as a person.

```
ca memory-stores records confirm RECORD_ID [flags]
```

### Examples

```
  ca memory-stores records confirm <note-id> --memory-store team-notes
```

### Options

```
  -h, --help                  help for confirm
      --memory-store string   the memory store's name or id (required)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores records](ca_memory-stores_records.md)	 - Manage the notes in a memory store

