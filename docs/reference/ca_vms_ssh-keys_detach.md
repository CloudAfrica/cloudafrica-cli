## ca vms ssh-keys detach

Take an SSH key away from a virtual machine

### Synopsis

Stops the key being installed on this VM. The key is not deleted. SSH_KEY is the name or id of any key on the VM, whoever owns it; `ca vms ssh-keys list` shows them. A key that is not on the VM is refused, so repeating a detach is refused too. Needs read:ssh-keys as well, to find the key on the VM.

```
ca vms ssh-keys detach SSH_KEY [flags]
```

### Options

```
  -h, --help        help for detach
      --vm string   the vm id or name (required)
  -y, --yes         do not ask for confirmation
```

### Options inherited from parent commands

```
  -o, --output string    output format: table, json or yaml (default table on a terminal, json otherwise)
      --profile string   profile to use (default $CLOUDAFRICA_PROFILE, then "default")
  -q, --quiet            print ids only
```

### SEE ALSO

* [ca vms ssh-keys](ca_vms_ssh-keys.md)	 - Manage the SSH keys on a VM

