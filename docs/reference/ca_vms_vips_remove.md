## ca vms vips remove

Take a VM out of a VIP's members

### Synopsis

Takes the VM out of the virtual IP's servers, so the VIP's traffic stops reaching it. The network permits it no longer needs come off shortly after the operation completes. What `ca vms vips add` refuses, this refuses too. Needs protected:network and access to both the VM and the VIP's VPC.

Waits for the operation to finish; --no-wait prints it and returns.

```
ca vms vips remove VIP [flags]
```

### Options

```
  -h, --help               help for remove
      --no-wait            print the operation and return without waiting for it
      --timeout duration   how long to wait for the operation (default 10m0s)
      --vm string          the vm id or name (required)
  -y, --yes                do not ask for confirmation
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca vms vips](ca_vms_vips.md)	 - Manage a VM's virtual IP membership

