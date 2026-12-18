## ca memory-stores records update

Correct a note

### Synopsis

Replaces the content of a note, and its visibility if given. The note's owner corrects it at once, and the old content is not kept. In a curated store, correcting another owner's shared note, or a convention as a store admin, only makes a proposal.

```
ca memory-stores records update RECORD_ID [flags]
```

### Examples

```
  ca memory-stores records update <note-id> --memory-store team-notes --content "Deploys run on Wednesdays"
```

### Options

```
      --content string        the new text (required)
  -d, --data string           the JSON request body: a literal, @file or @- (stdin); flags override its fields
  -h, --help                  help for update
      --memory-store string   the memory store's name or id (required)
      --visibility string     who reads it (unchanged when left out) (one of: STORE, PRIVATE)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores records](ca_memory-stores_records.md)	 - Manage the notes in a memory store

