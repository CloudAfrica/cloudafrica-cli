## ca vms tags set

Set the tags of a virtual machine

### Synopsis

Replaces the VM's whole tag map with the one in --data, then prints the VM with its new tags. A tag you leave out is removed, and {"tags":{}} clears them all. Needs write:compute.

Some fields of the request body have no flag; set them with --data.

```
ca vms tags set VM [flags]
```

### Examples

```
  ca vms tags set web-01 --data '{"tags":{"env":"prod","team":"web"}}'
  ca vms tags set web-01 --data '{"tags":{}}'
```

### Options

```
  -d, --data string   the JSON request body: a literal, @file or @- (stdin); flags override its fields
  -h, --help          help for set
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca vms tags](ca_vms_tags.md)	 - Manage tags

