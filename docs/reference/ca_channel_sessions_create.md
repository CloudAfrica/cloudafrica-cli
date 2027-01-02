## ca channel sessions create

Register a channel session

### Synopsis

Registers this session, or refreshes it when you give its --client-session. Keep the id it prints and pass it on later channel commands; -q prints the id alone. --team is needed when you are in more than one team.

```
ca channel sessions create [flags]
```

### Examples

```
  session=$(ca channel sessions create --repo example/app -q)
```

### Options

```
      --branch string           The branch you are working on.
      --client-session string   the session's id, to refresh it (left out: a new one)
  -d, --data string             the JSON request body: a literal, @file or @- (stdin); flags override its fields
      --harness string          The tool you run in.
  -h, --help                    help for create
      --host string             The machine you run on.
      --repo string             The repository you are working in.
      --team string             The team to work in, by name. Needed when you are in more than one.
      --ticket string           The ticket you are working on.
      --title string            a name for this session, which others who see it can read; your own sessions can post to it by this name (left out: keeps the one it has)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca channel sessions](ca_channel_sessions.md)	 - Register and end channel sessions

