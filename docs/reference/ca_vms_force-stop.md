## ca vms force-stop

Force a virtual machine off

### Synopsis

Cuts the VM's power without asking the guest. Writes not yet flushed may be lost. While a restart or shut down is waiting for the guest to stop, the force stop is handed to that operation, which is the one waited on; a restart then starts the VM again.

Waits for the operation to finish; --no-wait prints it and returns.

```
ca vms force-stop VM [flags]
```

### Examples

```
  ca vms force-stop web-01
```

### Options

```
  -h, --help               help for force-stop
      --no-wait            print the operation and return without waiting for it
      --timeout duration   how long to wait for the operation (default 10m0s)
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca vms](ca_vms.md)	 - Manage virtual machines

