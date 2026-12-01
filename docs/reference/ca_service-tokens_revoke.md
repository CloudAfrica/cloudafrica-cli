## ca service-tokens revoke

Revoke a service-account token

### Synopsis

The token stops working at once. Revoking narrows reach, so it needs no protected action. It also needs read:tokens, because the token is looked up first.

```
ca service-tokens revoke SERVICE_TOKENS_ID [flags]
```

### Examples

```
  ca service-tokens revoke tok_4ieopygwn6
```

### Options

```
  -h, --help   help for revoke
  -y, --yes    do not ask for confirmation
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca service-tokens](ca_service-tokens.md)	 - Manage service-account tokens

