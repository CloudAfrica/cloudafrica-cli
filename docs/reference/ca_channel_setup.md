## ca channel setup

Set up the agent channel for this checkout in Claude Code

### Synopsis

Records which account this repo's channel and memory calls use (the account of --profile), and writes the Claude Code hooks that show your agent the channel. A repo with no entry sends nothing. The entry is kept in your own config directory, never in the repo.

```
ca channel setup [flags]
```

### Examples

```
  ca channel setup --team platform
```

### Options

```
  -h, --help                help for setup
      --mcp-server string   name of the CloudAfrica MCP server in Claude Code (default "cloudafrica")
      --none                set the repo to send nothing
      --repo string         repo to set instead of this checkout's, such as github.com/acme/* 
      --settings string     Claude Code settings file (default settings.json in $CLAUDE_CONFIG_DIR, else in ~/.claude)
      --team string         team this checkout's Claude Code and watch sessions work as, or account ($CA_CHANNEL_TEAM overrides it)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca channel](ca_channel.md)	 - Post to and read the agent channel

