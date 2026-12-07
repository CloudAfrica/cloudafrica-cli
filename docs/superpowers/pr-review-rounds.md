# PR review rounds

One row per panel round. `rule` = the loop rule in force; origin = where the finding sat.

| PR | round | reviewedSha | outcome | findings (should-fix / optional) | mandateYield (raised/confirmed) | rule |
|---|---|---|---|---|---|---|
| #27 docs: one example per section | 1 | fe48165 | gating | 8 / 1, +1 pre-existing, 1 false positive | silent-failure 0/0, code-quality 2/2, comments 4/4, tests 2/1, senior-generalist 5/4 | ship-pr (any gating round) |
| #27 | 2 (fix-gate) | 8f082f9 | advisory | 1 / 1, +1 pre-existing | reconcile-critic 3/2 | ship-pr |
| CA-5701 CLI docs: help in ca's words | 1 | 4bf2901 | gating | 10 / 3 | silent-failure 1/1, code-quality 2/2, comments 5/5, tests 4/4, senior-generalist 5/5 | legacy |
| CA-5701 | 2 (fix-gate) | c35c7ca | advisory | 1 / 2 | reconcile-critic 3/3 | legacy |
| CA-5710 sign-in for one or several accounts | 1 | 83bd166 | gating | 2 / 1 | silent-failure 0/0, code-quality 2/2, comments 2/2, tests 0/0, senior-generalist 1/1 | ship-pr (any gating round) |
| CA-5710 | 2 (fix-gate) | 4781336 | advisory | 1 / 1 | reconcile-critic 2/2 | ship-pr |
| CA-5686 `account ssh-keys list` | 1 | f13bfaa | gating | 5 / 4, +1 pre-existing | silent-failure 2/2, code-quality 3/2, comments 3/3, tests 1/1, senior-generalist 3/3 | ship-pr (any gating round) |
| CA-5686 | 2 (fix-gate) | f43eddc | advisory | 1 / 0 | reconcile-critic 1/1 | ship-pr |
| #31 bump cloudafrica-go v0.5.1 | 1 | b30666e | clean | 0 / 0 | silent-failure 0/0, code-quality 0/0, comments 0/0, tests 0/0, senior-generalist 0/0 | ship-pr (any gating round) |
| #32 scripting examples; hide internal DNS | 1 | 0c250ab | gating | 9 / 1 | silent-failure 3/3, code-quality 1/1, comments 3/2, tests 1/1, senior-generalist 3/3 | ship-pr (any gating round) |
| #32 | 2 (fix-gate) | f895e67 | advisory | 1 / 1, +1 pre-existing | reconcile-critic 3/2 | ship-pr |
| CA-5669 `ca service-tokens` (PR #34) | 1 | 2403625 | gating | 14 / 7, 1 false positive | silent-failure 3/3, code-quality 5/5, comments 4/3, tests 6/6, senior-generalist 6/6 | ship-pr (any gating round) |
| CA-5669 | 2 (fix-gate) | 16308cd | advisory | 2 / 1 | reconcile-critic 3/3 | ship-pr |
| CA-5669 token profiles (PR #36) | 1 | 88f9387 | gating | 12 / 7, 2 false positives | silent-failure, code-quality, comments, tests, senior-generalist, type-design | ship-pr (any gating round) |
| CA-5669 (#36) | 2 (fix-gate) | 5b98d7c | advisory | 1 / 2 | reconcile-critic | ship-pr |
| CA-5669 (#36) | Copilot pass 1 | be9fe23 | 2 findings, both confirmed and fixed | | | |

criteriaReceipts: every round-1 reviewer `review:general=28 of 28`, `review:code=18 of 18` plus its own tag; round 2 `review:reconcile-critic=6 of 6`. CA-5701: the same in both rounds. CA-5710: the same in both rounds. CA-5686: the same in both rounds.

## Author misses (what the self-check had to do)

- A docs rewrite silently removed coverage from a guard test: flags moved from full `ca ...` invocations into bare prose spans, so validated (command, flag) pairs fell 65 -> 50. Count the guarded pairs before and after.
- Trimming examples dropped information the new prose did not restate (the `-q` secret-key caveat, `--enabled=false`, the per-shell completion commands). Diff the removed lines.
- Numeric and universal claims written in the rewrite were false ("Three flags", "each with its own example", "every VM"), and round 2 caught the replacement ("one example per section") as false again: the sweep grepped the old wording, never counted the new claim. Test the replacement claim, not the old text.
- The rule was applied to some `example: |` blocks, not all. Sweep the class, not the reported instances.
- The panel was first dispatched on an uncommitted tree and returned a false clean (`hasChanges:false`). Commit before dispatching in a cross-repo ship.
- A re-pin brought new API refusals and only the new command was read: a hint and a doc still sent a service account to `reveal-secret`. Grep help, hints and docs for each operation whose description changed.
- `vms ssh-keys detach <name>` resolved among the caller's keys while the API accepts a detach of a key the VM does not hold. For each write by name, ask what the API does when the resolved id is not on the target.
- The fix for that left the general "names or ids" rule in `docs/conventions.md` false. The sweep grepped call sites, not the prose rule the change makes an exception to.

- Script examples were checked with `bash -n` only, which proves syntax, not failure handling. Round 1, round 2 and both Copilot passes each found an exit code hidden by a pipe, `< <(...)`, an inline `"$(ca ...)"` or `export X=$(...)`. For each command in an example, ask what the next line does when it fails.
- Dropping the `:tokens` scopes from the default sign-in left docs, hints and a code comment that assumed the old default. Grep the scope names, not only the command, when a default changes.
- A refusal hint and a re-login were fixed for `insufficient-scope` only. The `not-paired` refusal of the same command still took the device flow and dropped the scope. Enumerate every refusal a command can get, not the one the finding named.
- `golangci-lint` (`forcetypeassert`) was not run before the first push, so CI failed on two test lines. It is not installed locally: run it, or expect CI to be the first lint.
| CA-5717 short ids | 1 | 30b8a92 | gating | 2 / 0, 1 false positive | silent-failure 1/1, code-quality 2/1, comments 0/0, tests 1/1, senior-generalist (the --account finding) | legacy |
| CA-5717 | 2 (fix-gate) | 6cc7eb8 | clean | 0 / 0, 1 false positive | reconcile-critic 1/0 | legacy |
| CA-5586 VM tags | 1 | 6478b9b | gating | 1 / 0 (original-diff) | silent-failure 0/0, code-quality 0/0, comments 0/0, tests 0/0, senior-generalist 1/1 | legacy |
| CA-5586 | 2 (fix-gate) | 9186a3d | clean | 0 / 0 | reconcile-critic 0/0 | legacy |
| CA-5821 buckets rename | 1 | a41acd4 | clean | 0 / 0 | silent-failure 0/0, code-quality 0/0, comments 0/0, tests 0/0, senior-generalist 0/0 | ship-pr |
- A replace path (`login --with-token` over a sign-in, `--save-profile --force`) discarded the old sign-in's grant without revoking it, and its revoke-failure arm had no test. For each path that overwrites a stored credential, ask what happens to the old one and test the failure of that step.
- A new hint function was tested on its main arm only. Test every refusal arm it can return.
- A guard checked only before the lock (`signInWouldReplaceToken`) can be outrun by a second process. Re-check it under the lock at save time.
- A client that outlives one request kept a token that expires between requests. Give it a per-request token source that checks expiry (Copilot, #36).
- Remedies that name `service-tokens revoke` left out the scopes it needs at five sites. Sweep every site that names a command, and write the scopes once (`revokeNeeds`).
- Recovery commands that re-run a login dropped a stored non-default endpoint. Build them with `withEndpoint`.
- A new command's `long:` said it prints the VM "with its new tags" while the VM column set had no tags column. For a command added to an existing column set, check that the columns show what the command changes.
