# Account, members, teams and billing

The account, its projects, members and teams, billing, and the activity log. Every command is in the
[reference](reference/ca.md).

## Account

`ca account get` shows the account you are signed in to, the scopes your sign-in or token holds, and the rate-limit budget left. `ca account limits` shows every limit that applies, with current usage where there is one, and needs no scope. `ca account backup-retention` shows how long a deleted VM's newest backup is kept. `ca account ssh-keys list` shows the SSH keys on the account's VMs; see [Compute](compute.md).

`ca activity list` shows the activity log. `--types` narrows it to kinds of resource, such as `vm,vpc`; `--subject-type` with `--subject-id` narrows it to one resource. `--types` and the subject pair do not mix. The log is newest first. A subject history is one page of at most 50 rows. You see the rows your scopes could read directly. Teammates show by display name, and an account service token as "Service token". It needs no scope of its own.

For example, the activity on one VM:

```sh
ca activity list --subject-type vm --subject-id <id>
```

```text
ID      STARTED                VERB                STATUS     ACTOR      ACTOR NAME  SUBJECT  SUBJECT NAME   REASON
971529  2026-12-01 10:47 SAST  vm.ssh_key_removed  SUCCEEDED  CUSTOMER   E2E C.      vm       globex-app-01
971528  2026-12-01 10:47 SAST  vm.ssh_key_added    SUCCEEDED  CUSTOMER   E2E C.      vm       globex-app-01
```

## Projects

`ca projects list` shows the projects and `ca projects get` one of them. `ca projects create` makes a project, `ca projects update` renames it and `ca projects delete` removes it.

A project's `--slug` is 2 to 5 letters or digits, starting with a letter, and is upper-cased (`prd` becomes `PRD`). `DEF` is reserved. Leave it out and it comes from the name (`Production` gives `PRD`). It cannot be changed afterwards. A name or slug that another project has is refused, ignoring case for the name.

`create` and `delete` need an account admin's own sign-in or personal token: an account service token is refused. `update` and `resources move` also take an account service token with `service_admin`. `delete` only removes an empty project. The default project and projects the platform manages cannot be deleted, and a project that holds resources is refused until you move them out.

`ca projects resources list` shows what a project holds, and `ca projects resources move` moves a resource into a project, named with `--project`. `list` includes kinds that cannot be moved out of the project: they still count toward it and stop it being deleted. A move works within one account, from whichever project holds the resource now, and repeating it changes nothing. Resources that belong to another resource, such as public IPs and firewall rules, cannot be moved.

For example, moving a VM into the `Default` project:

```sh
ca projects resources move "$(ca vms get web-01 -q)" --project Default
```

```text
ID              NAME     SLUG  DEFAULT  RESOURCES  CREATED
prj_e9a4n2omvb  Default  DEF   yes      14         2026-08-08 10:49 SAST
```

## Members

`ca members list` shows the account's members. `ca members create` invites someone by email, with `--role`, and `ca members delete` removes a member. `ca members role set` changes a member's role. `ca members resend-invitation` and `ca members cancel-invitation` act on a pending invitation.

A role is `operator`, `admin`, `billing` or `viewer`. Only an owner can grant `billing` or change a role to or from it. `ca` cannot grant or transfer ownership, so `owner` is refused, and so is changing an owner's role. `role set` also works on a pending invitee.

`create` leaves the invitation pending until the person accepts it, so they have no access when it returns. Inviting someone already accepted changes nothing. `list` includes pending invitees. `resend-invitation` and `cancel-invitation` are refused once the invitation is accepted: remove that member with `delete`, which also revokes their personal API tokens for this account, so a token they hold stops working here.

A member is named by email. `create`, `delete` and `role set` need the `protected:team` scope:
`ca auth login --scope protected:team` (see [Signing in](auth.md)).

For example, inviting an operator:

```sh
ca members create --email jo@example.com --role operator
```

## Teams

A team groups people and service tokens of the account. `ca teams list` shows the teams, and `ca teams create` makes one. `ca teams members list` shows who is in a team, and `ca teams members add` and `ca teams members remove` change that.

A new team has no members, not even you. Only members can read a closed team's content: `--closed` creates one. Deleting a team, and opening or closing an existing one, is done in the portal.

An owner or admin sees every team, and anyone else sees open teams and their own. A service token sees open teams only, and cannot list a team's members.

A team is named by name or id. A member is given by id: `--user` takes the user id that `ca members list` shows, not an email, and `--service-token` the id that `ca service-tokens list` shows. Adding someone already in the team changes nothing. Removing someone who is not in it is refused.

`create`, `add` and `remove` need an owner or admin signed in as a person, with the `protected:team` scope: `ca auth login --scope protected:team`. A service token is refused.

For example, creating a closed team and adding a person to it:

```sh
ca teams create --name platform --closed
ca teams members add --team platform --user usr_4ieopygwn6
```

## Billing

`ca billing balance` shows the outstanding balance and `ca billing accrual` the month-to-date accrual. `ca billing details get` shows the billing details and `ca billing details set` changes them. `ca transactions list` shows invoices and credit notes.

`billing accrual` is a reading from the usage ledger, not an invoice. It is one total, in rands, for the whole account across every billed resource type, never for one type. `--as-of` reads it at a past instant (ISO 8601). `ca transactions list` is newest first, and credit notes are negative and appear once posted to the accounting system. If credit notes cannot be read, the list fails instead of leaving them out.

`billing details set` changes the fields you give and keeps the rest. On an account with no billing record yet, the address must be complete. A country code cannot be cleared. It needs `protected:billing`: `ca auth login --scope protected:billing`.

For example, changing the billing email:

```sh
ca billing details set --billing-email accounts@example.com
```
