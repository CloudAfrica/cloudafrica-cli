## ca memory-stores records erase

Erase notes by subject or owner

### Synopsis

Deletes many notes at once: give exactly one of --subject and --owner. --subject deletes every note with that subject, whoever owns it, private ones included. --owner deletes every note of one owner (user:<id> or service:<id>), with their waiting proposals, and is for a store admin; it leaves conventions. Conventions with the --subject are kept unless you are a store admin, and counted. Needs the account's write tier. It cannot be undone.

```
ca memory-stores records erase [flags]
```

### Examples

```
  ca memory-stores records erase --memory-store team-notes --subject old-project
```

### Options

```
  -h, --help                  help for erase
      --memory-store string   the memory store's name or id (required)
      --owner string          every note of this owner: user:<id> or service:<id>
      --subject string        every note with this subject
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

