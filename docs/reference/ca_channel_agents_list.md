## ca channel agents list

List live channel sessions

### Synopsis

Lists the sessions seen in the last two hours that you may see, your own included. Inside a Claude Code session that `ca channel setup` covers, --client-session defaults to that session. Without a session, closed teams are left out.

```
ca channel agents list [flags]
```

### Examples

```
  ca channel agents list
```

### Options

```
      --client-session string   
  -h, --help                    help for list
      --max-sessions int        the most sessions to return
      --ticket string           
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca channel agents](ca_channel_agents.md)	 - See the live channel sessions

