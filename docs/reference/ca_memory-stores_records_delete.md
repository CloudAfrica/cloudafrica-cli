## ca memory-stores records delete

Forget a note

### Synopsis

Deletes a note at once. Only the note's owner may delete it. `ca memory-stores records erase --subject` deletes every owner's notes with that subject, and needs only the account's write tier.

```
ca memory-stores records delete RECORD_ID [flags]
```

### Examples

```
  ca memory-stores records delete <note-id> --memory-store team-notes
```

### Options

```
  -h, --help                  help for delete
      --memory-store string   the memory store's name or id (required)
  -y, --yes                   do not ask for confirmation
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores records](ca_memory-stores_records.md)	 - Manage the notes in a memory store

