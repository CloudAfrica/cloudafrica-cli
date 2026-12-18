## ca channel hook

Run a Claude Code hook (written by `ca channel setup`)

### Synopsis

Reads a Claude Code hook's input on stdin. `ca channel setup` writes the entries that run it.

```
ca channel hook EVENT --harness claude-code [flags]
```

### Options

```
  -h, --help   help for hook
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca channel](ca_channel.md)	 - Post to and read the agent channel

