## ca teams create

Create a team

### Synopsis

Creates a team with no members, you included: add them with `ca teams members add`. Only members can read a closed team's content. A team is deleted, opened or closed in the portal. Needs an owner or admin signed in as a person, and protected:team; a service token is refused.

```
ca teams create [flags]
```

### Examples

```
  ca teams create --name platform --closed
```

### Options

```
      --closed        only members can read the team's content; a team is open when you leave this out
  -d, --data string   the JSON request body: a literal, @file or @- (stdin); flags override its fields
  -h, --help          help for create
      --name string   the team's name; it cannot contain a slash or match another team's (required)
  -y, --yes           do not ask for confirmation
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca teams](ca_teams.md)	 - Manage teams of people and service tokens

