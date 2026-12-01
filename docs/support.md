# Support

`ca support tickets list` shows the account's tickets and `ca support tickets get` one ticket with its conversation. `ca support tickets create` raises a ticket, `ca support tickets reply` adds a reply and `ca support tickets resolve` resolves it.

`list` shows the most recently updated first. `--status` filters by status (`open`, `waiting-on-you`, `resolved` or `closed`) and `--search` by text. `get` shows the description and the visible conversation, oldest first. Internal notes are never shown. A later reply reopens a resolved ticket.

With a personal token, tickets are raised and answered as that person. An account or service token must say whom it acts for: `create` takes `--requester-email` and `reply` takes `--author-email`. A personal token must not pass either. `--resource-id` on `create` names a resource in the account that the ticket is about.

A ticket is named by its reference number. Every flag is in the [reference](reference/ca_support_tickets.md).

For example, raising a ticket:

```sh
ca support tickets create --subject "Backup failed" --description "The nightly backup of web-01 failed"
```

```text
REFERENCE   ID              SUBJECT        STATUS  RAISED BY  UPDATED
5000000012  tkt_3nyui6ij25  Backup failed  open    Globex T.  2026-12-01 13:19 SAST
```
