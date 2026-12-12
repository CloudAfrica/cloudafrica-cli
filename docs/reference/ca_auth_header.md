## ca auth header

Print an Authorization header, for a tool that fetches one from a command

### Synopsis

Print the selected profile's Authorization header as a JSON object on stdout, for a tool that runs a command to get its request headers (such as Claude Code's headersHelper). An access token that is about to expire is refreshed first. It never prompts and never opens a browser. When the session has ended, it prints nothing on stdout, names `ca auth login` on stderr and exits 4. CLOUDAFRICA_TOKEN, when set, is printed instead of a profile, as for every other command.

The header is a bearer credential: keep it out of logs and files.

```
ca auth header [flags]
```

### Examples

```
  ca auth header --profile memory
  {"Authorization":"Bearer eyJ..."}
```

### Options

```
  -h, --help   help for header
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca auth](ca_auth.md)	 - Sign in, sign out and list profiles

