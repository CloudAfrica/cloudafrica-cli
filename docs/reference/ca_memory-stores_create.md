## ca memory-stores create

Create a memory store

### Synopsis

Creates a memory store for the account. A PLAIN store is the default; --mode CURATED makes a curated one. Store names are unique and hold no slash. Needs the account's write tier, which a read-only credential does not hold.

```
ca memory-stores create [flags]
```

### Examples

```
  ca memory-stores create --name team-notes
```

### Options

```
  -d, --data string     the JSON request body: a literal, @file or @- (stdin); flags override its fields
      --default-store   make this the account's default store
  -h, --help            help for create
      --mode string     the store's mode (PLAIN when left out) (one of: PLAIN, CURATED)
      --name string     the store's name (required)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca memory-stores](ca_memory-stores.md)	 - Manage memory stores and their notes

