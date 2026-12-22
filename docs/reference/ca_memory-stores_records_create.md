## ca memory-stores records create

Store a note

### Synopsis

Stores a note that you own. The status is STORED, or DUPLICATE when a note of yours, or a convention, means nearly the same: the id then names that one and nothing is stored. Text that cannot be embedded is not checked. In a curated store a convention comes back PROPOSED: a store admin decides it. Content that looks like a credential is refused. Set attributes with --data. --repo-key files the note under a repo, as a ref such as `repo:github.com/acme/app`.

Some fields of the request body have no flag; set them with --data.

```
ca memory-stores records create [flags]
```

### Examples

```
  ca memory-stores records create --memory-store team-notes --content "Deploys run on Tuesdays" --tag deploys
```

### Options

```
      --category string       the note's category
      --content string        the note's text, at most 4000 characters (required)
  -d, --data string           the JSON request body: a literal, @file or @- (stdin); flags override its fields
  -h, --help                  help for create
      --memory-store string   the memory store's name or id (required)
      --ref stringArray       what the note refers to (repeat the flag for each value)
      --repo-key string       the git remote as host/path, stored as a repo: ref
      --subject string        what or whom the note is about
      --tag stringArray       a tag (repeat the flag for each value)
      --visibility string     who reads it (STORE when left out); a service token cannot write PRIVATE (one of: STORE, PRIVATE)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores records](ca_memory-stores_records.md)	 - Manage the notes in a memory store

