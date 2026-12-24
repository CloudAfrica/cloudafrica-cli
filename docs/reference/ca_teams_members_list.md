## ca teams members list

List a team's members

### Synopsis

Lists a team's people and service tokens by name. You must be in the team or allowed to see the account's members; for a closed team, in it or allowed to manage members. A service token is refused.

```
ca teams members list [flags]
```

### Examples

```
  ca teams members list --team platform
```

### Options

```
      --cursor string   with --limit, the page to fetch (the previous page's nextCursor)
  -h, --help            help for list
      --limit int       fetch one page of at most this many rows (the route's cap applies) and print it as returned
      --team string     the team's name or id (required)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca teams members](ca_teams_members.md)	 - Manage a team's members

