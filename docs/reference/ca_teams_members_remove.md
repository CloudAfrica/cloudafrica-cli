## ca teams members remove

Remove a member from a team

### Synopsis

Removes one person or one service token, by id. A person removed from a closed team loses access to its content. Someone who is not in the team is refused, so repeating a removal is refused too. Needs an owner or admin signed in as a person, and protected:team; a service token is refused.

```
ca teams members remove [flags]
```

### Examples

```
  ca teams members remove --team platform --user usr_4ieopygwn6
```

### Options

```
  -d, --data string            the JSON request body: a literal, @file or @- (stdin); flags override its fields
  -h, --help                   help for remove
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

