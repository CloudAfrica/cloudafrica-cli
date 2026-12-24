## ca teams list

List the account's teams

### Synopsis

Lists teams by name. An owner or admin sees every team; anyone else sees open teams and their own. A service token sees open teams only, and MEMBER is always no for it.

```
ca teams list [flags]
```

### Examples

```
  ca teams list
```

### Options

```
      --cursor string   with --limit, the page to fetch (the previous page's nextCursor)
  -h, --help            help for list
      --limit int       fetch one page of at most this many rows (the route's cap applies) and print it as returned
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca teams](ca_teams.md)	 - Manage teams of people and service tokens

