## ca buckets rename

Change a bucket's display name

### Synopsis

Changes the bucket's display name. The bucket's name stays the same, and so does everything that refers to it. --display-name "" clears the display name. Needs write:s3. Needs read:s3 as well: the bucket is found through your bucket list, even by id.

```
ca buckets rename BUCKET [flags]
```

### Examples

```
  ca buckets rename logs-7f3a --display-name backups
```

### Options

```
  -d, --data string           the JSON request body: a literal, @file or @- (stdin); flags override its fields
      --display-name string   The new display name, at most 120 characters. Empty clears it. (required)
  -h, --help                  help for rename
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca buckets](ca_buckets.md)	 - Manage object storage buckets

