## ca service-tokens list

List the account's service-account tokens

### Synopsis

Includes revoked and expired tokens. The secret is never returned: it is shown once, when the token is created.

```
ca service-tokens list [flags]
```

### Examples

```
  ca service-tokens list
```

### Options

```
  -h, --help   help for list
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca service-tokens](ca_service-tokens.md)	 - Manage service-account tokens

