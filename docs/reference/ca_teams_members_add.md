## ca teams members add

Add a member to a team

### Synopsis

Adds one person or one service token, by id. Adding someone already in the team changes nothing. Needs an owner or admin signed in as a person, and protected:team; a service token is refused.

```
ca teams members add [flags]
```

### Examples

```
  ca teams members add --team platform --user usr_4ieopygwn6
  ca teams members add --team platform --service-token tok_4ieopygwn6
```

### Options

```
  -d, --data string            the JSON request body: a literal, @file or @- (stdin); flags override its fields
  -h, --help                   help for add
      --service-token string   a service token's id (ca service-tokens list shows it)
      --team string            the team's name or id (required)
      --user string            a person's user id (ca members list shows it)
  -y, --yes                    do not ask for confirmation
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca teams members](ca_teams_members.md)	 - Manage a team's members

