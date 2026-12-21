## ca memory-stores update

Change a store's settings

### Synopsis

Changes a store's settings. A setting you leave out is not changed. You must be a store admin signed in as a person. --admin replaces the whole list, so keep yourself in it to stay an admin. --hygiene AUTO deletes notes every night: a near-duplicate of the same owner's note at once, and a note unused for 90 days, 14 days after it is flagged. --quality-eval=true runs an eval every night: a platform chat model writes test questions from the records, private ones included, and embeds them. Both uses are billed to the account.

```
ca memory-stores update MEMORY_STORE [flags]
```

### Examples

```
  ca memory-stores update team-notes --hygiene REPORT
```

### Options

```
      --admin stringArray                    a store admin, user:<id>; the list replaces the old one (repeat the flag for each value)
  -d, --data string                          the JSON request body: a literal, @file or @- (stdin); flags override its fields
  -h, --help                                 help for update
      --hygiene string                       REPORT only reports; AUTO deletes notes every night (one of: REPORT, AUTO)
      --peer-review-tag-prefix stringArray   a tag prefix that is peer-reviewed (repeat the flag for each value)
      --quality-eval                         run a quality eval every night
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores](ca_memory-stores.md)	 - Manage memory stores and their notes

