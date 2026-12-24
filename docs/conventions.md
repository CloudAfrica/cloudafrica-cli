# Conventions

Every command follows these, and every command has `--help`.

- **Names or ids.** Where a command takes a VM, memory store, VPC, SSH key, VIP, placement group, bucket, access key,
  project or team as its argument or through a flag such as `--vm`, a name works as well as an id; a member is
  named by email and a support ticket by its reference number. `ca teams members add` and `remove` are the
  exception: they take a person or a service token by id only. A flag ending in `-resource-id`
  (`--vpc-resource-id`, `--bucket-resource-id`) is sent as given and needs the id: `ca vpcs get main -q`
  prints it. An id is the resource's prefix, `_` and 10 characters, such as `vm_4ieopygwn6`. A value of
  that shape with the right prefix is used as an id without listing anything, except for the two kinds
  of value below. A name that matches nothing is refused; one that matches several is refused with
  their ids. When the names cannot be listed (the credential lacks the scope, say), the value is used as
  an id. Two kinds of value are looked up on the resource that holds them: the SSH key of
  `vms ssh-keys detach` on the VM, and a VIP in its VPC. There, an id or name that is not found is
  refused, and so is the command when the list cannot be read. A memory store's id is a UUID, used the
  same way.
- **Waiting.** A command that starts an operation waits for it, printing progress on a terminal, and
  exits 1 if it fails. `--no-wait` prints the operation and returns; `ca operations wait` follows it later.
- **Confirmation.** Deletes and protected actions ask first on a terminal; off a terminal they need
  `--yes`.
- **Request bodies.** Flags set the top-level fields; `-d/--data` takes the whole JSON body
  (`-d @file.json` or `-d @-` for stdin), and flags given with it win. `vms create` takes flags
  only, and `memory-stores import` takes NDJSON lines in `-d`.
- **Lists** follow every page. `--limit N` prints one page as the API returns it; the next page is
  `--limit N --cursor <next>`.
- **Output** is a table on a terminal and JSON otherwise; `-o table`, `-o json` or `-o yaml` chooses one, and `-q` prints ids only (the
  secret key for `bucket-keys create` and `reveal-secret`; `service-tokens create` ignores `-o` and `-q`
  and always prints just the secret; `memory-stores export` and `channel watch` always write NDJSON and refuse both). JSON and YAML are the API's response as
  returned, with three exceptions. A list followed across pages prints its rows as one array (`--limit`
  prints the page as returned). A command that starts an operation prints the finished operation, or
  with `--no-wait` just `{"operationId": "..."}`. A creation answered with the new resource's address and no
  body prints `{"id": "..."}`.

## Operations

`ca operations get` shows an operation, `ca operations wait` waits for it to finish and `ca operations cancel` asks for it to be cancelled. Each takes the operation's id.

For example, following an operation that `--no-wait` left running:

```sh
ca operations wait <operation-id>
```

## Exit codes

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | API error, or a failed operation |
| 2 | usage error, or `ca update` refused (a development build, or a directory it cannot write to) |
| 3 | waiting for an operation timed out (`--timeout`), the pairing of `CLOUDAFRICA_TOKEN` by `ca auth elevate` was not confirmed in 5 minutes, or `ca update` timed out reaching GitHub |
| 4 | not signed in, or the session ended (`ca auth login`) |
| 5 | protected action refused. A sign-in is not paired or lacks the scope: run `ca auth login` and approve it. A personal token is not paired or lacks the scope: check its scopes, then run `ca auth elevate`. A service account lacks the `protected:` scope. The message names the remedy. A service account with too little access exits 1. |
