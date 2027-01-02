# Traps

Author misses the PR review caught. Check these before opening a PR.

- **A spec's list is a checklist.** When a spec enumerates what a doc or command must cover, tick
  each item against the diff; the token-elevation README shipped missing three items its spec listed.
  A test line counts only when an assertion fails without the behaviour: "`channel setup` uses
  `Options.Executable`" had none until review (#50).
- **The write of a command's deliverable checks its error.** If stdout carries the result a script
  captures (a secret, a Location), a failed `fmt.Fprint*` must return an error, or the command exits
  0 with nothing captured. Pin it with an `h.failStdout` test per command (missed again on #8).
  The response can lack the deliverable too: run each such command on a replay, an empty 200/201/204,
  `available:false` and with `-q`, and see what a script captures (`bucket-key create|reveal-secret`,
  #13: `-q` printed the key id, a replay and an empty 204 exited 0).
- **Say what `ca` does, not what the gateway does.** A comment or help line about server behaviour
  is a claim about another repo; state ca's own rule, or cite the gateway source. Tell: a help line
  whose subject is "the API" or "the gateway". #29 rewrote a verified "ca looks the bucket up" into an
  unsourced "the API looks the bucket up"; a sentence true of both ("the bucket is found through your
  bucket list") needed neither.
- **A command's own precondition runs before anything that fails with other advice.** `ca k8s token`
  checked for CLOUDAFRICA_TOKEN inside `withSession`, so a shell with no token got "run `ca auth
  login`" from the session first. Run the command in an empty environment before trusting a guard.
- **When a remedy is wrong, enumerate every error path of the command.** The pre-check fixed the
  missing token; a 401 and an insufficient-scope refusal still printed the generic sign-in hint.
- **A rewrite asserts what it leaves alone and what it must not carry.** `rewriteKubeconfig` was
  tested only on the fields it set; nothing checked the CA data and contexts survived, and a static
  token beside `exec` survived too, against the README's "holds no credential" (Copilot, #8).
- **Every failure branch of a fetch gets a fake knob and a test.** Non-200, empty body and bad
  YAML on `ca k8s kubeconfig` had none, nor had the argv0-derived exe name. Revert each branch of a
  retry loop (state reset, mid-request cancel) and see a test go red (#24).
- **Test every branch a flag-dependent path reaches.** A reused-secret path that is paired on the
  first response does not cover the browser/poll branch; set the poll count so both run.
- **Pin a length or range boundary with the off-by-one value.** A test value at the minimum passes
  when the minimum is lowered; add the value one below it as a refused case. `>= 500` served only 503
  in its test, so `== 503` stayed green (#24).
- **Run golangci-lint locally** (`go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run`);
  CI fails on staticcheck quick-fixes and forcetypeassert that `go vet` does not report (missed again
  on #11).
- **Every enum state gets a branch and a test.** A `== CURRENT` check with an `else` lumps the
  other four upgrade states together; switch over the generated consts and add a table row each.
  A state the API may add later ends a wait with an error, never a loop (#11).
- **`--wait` never exits 0 without waiting** unless the end state already holds. Each early return
  (no operation id, nothing to do) checks the flag.
- **A substring assertion must not match its negation.** `"ready"` is in `"not ready"`; assert the
  whole row, and include the negative case. A new column set pins its header line and every cell of
  a row filled in every column, so a swapped path fails; a prefix match leaves the tail unpinned
  (#12, then #13 again: `contains` on loose tokens passed with two columns swapped).
- **Read the SDK's description before naming a column.** `quotaBytes` is the priced usage, not a
  limit; the header QUOTA told a customer the wrong thing (#13). Open the field's description.
- **Trace every flag value in an example or help text through the executor.** Body fields are sent
  verbatim and only path params resolve names, so `--bucket-resource-id logs-7f3a` sent a name where
  the API wants an id, and the SDK's "id, not its name" help sat on a flag that does resolve names.
  Run `ca <cmd> --help` for each override; a backticked span in help becomes the pflag metavar (#13).
  Before review, run every new `example:` through a built `ca` with an empty `HOME`: `Error: usage` means the
  line is wrong (#53: a positional on a command that takes a flag).
- **A remedy string is a claim about another command.** The reveal-secret hint said to delete the
  key; the API refuses to delete the master key, which is the one most likely revealed. Check the
  remedy against the API contract and test it on the case that triggers it (#13). A re-pin can falsify one:
  the API began refusing service accounts on `reveal-secret` while a hint still sent them there, so grep help,
  hints, docs and test comments for each operation whose description or responses changed (a newly
  published 201 body left a test saying the create returns none).
- **Copy no helper by hand.** k8s inlined vm's 202 handling and drifted; reuse or factor it.
- **A dependency bump checks what the dependency reports.** cloudafrica-go v0.2.0 kept `Version`
  at 0.1.0, so `ca` 0.2.0 printed the wrong SDK; `TestSDKVersionMatchesGoMod` now pins it, and run
  `ca version` on the release before calling it done.
- **Test install.ps1 on both Windows shells.** `pwsh` and Windows PowerShell 5.1 differ (the
  redirect target is `ResponseUri` on 5.1, `RequestMessage.RequestUri` on 7); the `install-windows`
  job runs `scripts/test-install.ps1` under each, and a fake must answer in the edition's shape.
- **Never `Select-Object -First 1` a native command whose file you then replace.** It stops the
  pipeline without waiting, and the process still holds the exe ("being used by another process").
- **Windows PowerShell wraps long warnings even into a file** — match message text whitespace-free.
- **Under `irm | iex` the installer inherits the caller's scope:** throw rather than exit (an exit
  closes the shell, pinned by the test's sentinel), and `Set-StrictMode -Off` inside the function.
- **Validate a downloaded binary before it replaces anything**; a broken one installed over ours
  then reads as a foreign program and blocks the next install.
- **Split an error by kind before choosing the remedy.** `MkdirTemp` failing as permission denied
  earns "run with sudo"; every other cause returns the wrapped error. One branch for both told a
  full disk to use sudo (`ca update`, #10).
- **A zero-value enum must not mean an outcome.** `State` starts at `iota + 1`, so an unset result
  matches no reported state.
- **A probe that fails has two answers:** it ran and exited non-zero (not ours, leave it quietly),
  or it never started or timed out (unknown, warn). Folding both into one answer warns about a
  foreign program or overwrites an unknown one.
- **A child process gets no credentials it does not need.** Strip `CLOUDAFRICA_*` from anything
  `ca` runs that is not `ca` doing the user's request, such as a version probe of a sibling binary
  (Copilot, #10).
- **Name the command the way the user invoked it.** A notice or remedy uses `a.exe()`, so a user
  running `cloudafrica` is not told to run `ca`, which may be another program (Copilot, #10). Again in
  #50: grep each new error string for a literal `ca `.
- **A rename keeps the source's mtime;** age a renamed file by a timestamp in its name, not by its
  ModTime. Any cleanup that may run while another process is mid-swap leaves young files alone
  (Copilot, #10).
- **Every input form of a body flag gets a refused case.** `--data` took `null`, an array, and a
  valid object followed by trailing content; each needs a test (#11).
- **A decode error is never discarded.** A 2xx whose body is not JSON, a list page missing its rows
  key or with a non-string cursor, is an error, not an empty result (#11).
- **Every overlay section gets a generator refusal test.** A stale noun, an unknown converter or an
  unused column set passed silently until each had one (#11).
- **A fallback covers every failure of the thing it falls back from.** The name lookup fell back to
  the id only for one named scope; any list failure but 401 or a cancelled context must (#11).
- **An "at least one of" check counts every way a field can be given,** `--data` included (#11).
- **A PR body's rule is a claim about the code.** "An unlisted operation fails generation" was
  false; check it against the code path before writing it (Copilot, #11).
- **Read page-size and mode rules off the spec's own text, per route.** A global page size sent
  `limit=200` to `/v1/activity`, which takes 1 to 50; the same route's two modes cannot mix, and
  `--limit` and `--cursor` bypassed both checks until probed one flag away (#14).
- **A fixture fills every field a column reads.** A blank time or address column keeps a wrong path
  green; assert full rows, and revert a path to see the test go red (#14).
  Before review, list the `output:` entries the diff adds or changes and name the table test for each. It
  recurred in #53: two new column sets had no test and a new column's fixture cell was blank.
- **A write whose body fields are all optional needs `atLeastOne`.** Without it the bare command sends `{}`,
  changes nothing and exits 0 (#53).
- **A multi-flag mode needs all its flags, non-blank.** `--subject-type` alone reached the API (Copilot, #14).
- **A summary view must not hide the thing the command is for.** `support ticket get` showed a
  message count and no message text (Copilot, #14). `vpcs internal-dns get` read `active` while its
  `clashes` and `skipped` arrays were not in any column (panel, #23): list every field of the response DTO
  against the columns, and give each one left out a `tableNote` line (`internal/cli/secrets.go`) when it
  can be non-empty.
- **A command with no positional argument must not print its verb twice in its usage line.** `genCommand`
  trimmed the verb off `use` and, with nothing to trim, passed it on (`usage: ca vpcs internal-dns set set`, #23).
- **A new group can derive a bogus singular alias.** `internal-dns` gave `internal-dn`;
  `TestEveryAliasIsAV090Name` rejects it until the group is listed under `aliases:` in `commands.yaml` (#23).
- **Run each deliverable command with `-q` on the response it really gets.** `member create -q`
  printed nothing because the response keys on `userId` (#14).
- **A doc claim about a flag comes from the CLI, not the API's description.** `vm restore` was documented
  as taking RFC 3339, `--cursor` without `--limit`, and every resource flag as taking a name; none held
  (#15). Read the code path or run it.
- **A `$(ca …)` capture of a confirm command needs `--yes`**, since a capture is not a terminal (#15).
- **`git add -N .` stages deletions**, so `git diff --exit-code` after it misses a removed file; check
  `git status --porcelain` instead (#15).
- **A guard on a value read back from the API must also cover the read failing.** The `--account` mismatch check sat
  in the success arm of `fetchAccount`, so a 503 saved the profile with its account wiped and exited 0 (#18).
  Test the guard with the lookup failing, not only with it disagreeing.
- **Compare endpoints with `sameOrigin`, never `==`.** A raw string compare dropped the stored account when the
  host was spelled in another case (Copilot, #18).
- **A hint that names a command names the selected profile too** (`--profile <name>`), or following it acts on
  `default` (Copilot, #18). Missed again in #60, where a kubeconfig began to pin a profile: walk each
  profile kind (default, named, `--only-scope`, saved token) through every hint the command can print,
  including those from `errors.go` and `auth.go`. Tell: a test that only seeds `default`.
- **Removing a client-side refusal opens every credential kind to that call.** Check what each one is
  told when the API refuses it (#60: a saved token was told to create a new token that could never work).
- **`access_denied` is also a user pressing Deny**; word a refusal neutrally rather than as "the page refused" (#18).
- **A test of a rejected sign-in asserts which grant was revoked** (the new one, not the profile's), and the
  warning when the revoke fails (Copilot, #18).
- **`git add -A` in the shared main checkout is blocked by a hook**; work in a worktree and `git add` explicit paths (#18).
- **A new heading captures everything below it.** A `###` inserted mid-section moved the `--account` and
  `--scope` paragraphs under "another machine"; read what falls under each heading after inserting one (#24).
- **An injected seam hides its production default.** Every test passed a `Wait`, so a zero or ignored timer
  stayed green; one test leaves each seam nil (#24).
- **A test name states the path it runs.** `...ExpiryNames...` set a short `Timeout` and never expired the
  code (#24).
- **A type's second consumer re-reads every field's comment.** `LoginOptions` still described only the
  browser flow once `DeviceLogin` took it (#24).
- **A retry keyed on error type enumerates every error the helper returns.** `postForm` returned a body read
  failure bare, so the poll ended on a lost answer it promised to repeat (#24).
- **A doc sentence about every command needs a test over every command.** "Its help says which `protected:`
  scope it needs" was backed by a test over generated commands only, and `k8s upgrade-workers` is
  hand-written (#28).
- **A value in an example is computed, not typed.** The `vms restore` epoch decoded to a year before the date
  in its own comment, and the `backup-policy set` example left out the retention its help requires (#28).
- **"Deletes and some other commands" is a claim about every delete.** Enumerate the class before writing
  it: five deletes are not protected (#28).
- **Undo a test-breaking edit from a copy, not with `git checkout`.** Checking out the file also discarded an
  uncommitted fix in it (#28).
- **Text from another component is not its lifetime.** The portal's "open the account in the portal" became
  "the account you last opened", but that account lives in the portal session and goes when it ends. Open the
  state's scope (session, request, stored) before writing how long it holds (#29, author).
- **A hint that suggests a new profile gets a new profile's defaults.** "Sign in under a new profile" dropped a
  stored non-default endpoint, since a new profile takes CLOUDAFRICA_ENDPOINT or the default. Run the suggested
  command as written from the state that printed it (#29, Copilot).
- **Resolve a name against what the target holds.** `vms ssh-keys detach <name>` looked among the caller's keys, so
  it could report success and leave another member's same-named key on the VM. The API accepted that
  no-op then. It now answers 404 for a key that is not on the VM, but a lookup in the wrong list still picks the
  wrong key.
- **An exception to a general rule edits the rule.** A command that stops following `docs/conventions.md` leaves
  that page false; grep `docs/*.md` for the rule, not only for the command.

- **An SDK bump can bring a REST route into help.** A new API description that names `GET /v1/...` fails
  `TestHelpSpeaksCLI` once it is generated into a command's help. Give that command a `long:` in CLI words in
  `commands.yaml` (#31, author).
- **Hiding an unreleased feature hides every mention of it.** `cmd.Hidden` drops the reference pages, but the
  hand-written `docs/*.md`, other commands' help and `auth.md`'s table still name it.
  `TestHiddenCommandsAreNotNamed` catches a `ca <hidden>` spelling; grep `docs/` and `commands.yaml` for the
  feature's plain name too, which no test sees.
- **New data can make an old guard load-bearing.** Giving `vip` and `ssh-key` an `idPattern` made `parent == nil &&` in `resolveName` decide something for the first time, and no test failed without it. When a table entry gains a field, remove each condition that reads it and see which test fails.
- **Convert a value at every source.** The long account id was shortened when read from the profile, not when given to `--account`. Convert where the sources meet.
- **A path that overwrites a stored credential owns revoking the old one.** `login --with-token` over a sign-in and `--save-profile --force` dropped the replaced grant's server side. Revoke it, warn on stderr if that fails, and test the failing arm (#36).
- **A guard checked before the lock is checked again under it.** `signInWouldReplaceToken` ran only up front, so a second process could save a token profile in between (#36).
- **A client that outlives a request needs a token source that checks expiry per request.** A one-time pre-check let a token expire between requests and be sent anyway (#36, Copilot).
- **A remedy that names a command lists the scopes it needs.** `service-tokens revoke` needs `read:tokens` and `write:tokens`: five sites said only "revoke it". Write the scopes once (`revokeNeeds`), and grep every site that names the command (#36).
- **A recovery command that re-runs a login carries the stored non-default endpoint.** Build it with `withEndpoint` and run it as written from the state that printed it (#36; same rule as #29).
- **A script example's exit codes are checked by running it, not by `bash -n`.** Review found an exit code hidden by a
  pipe, `< <(...)`, an inline `"$(ca ...)"` and `export X=$(...)`. For each command in an example, ask what the next line does when it fails.
- **A docs rewrite keeps its guarded pairs and its removed information.** Moving flags from full `ca ...` invocations into prose
  dropped the validated (command, flag) pairs from 65 to 50. Count them before and after, and diff the removed example lines (a `-q` caveat, `--enabled=false`).
- **Test the replacement claim, not the old wording.** "Three flags" became "one example per section", false again, because the sweep grepped the old text.
- **A changed default is grepped by its value.** Dropping the `:tokens` scopes from the default sign-in left docs, hints and a comment that assumed the old default.
- **A new `login` flag joins the `--with-token` refusal list in the same commit.** `--only-scope` was silently ignored with `--with-token`. Assert the stderr text: an empty-stdin usage error exits the same code and hides the miss (#40).
- **A new per-profile mode changes every remedy that says `ca auth login`.** Grep `ca auth login`, and sweep each hint and offer. A hint's predicate is the function that gates the offer (`limitedCannotFix`), never a second copy (#40).
- **A suggested command that replaces a stored set lists the whole set.** `--only-scope protected:tokens` dropped the profile's other scopes. Name every scope, or give the plain form that reuses the stored set (#40).
- **A test that makes room for a result you cannot explain is hiding a defect.** A dropped write was
  sometimes sent twice, and the test allowed it: `net/http` resends a request that has an
  `Idempotency-Key` and `GetBody`. Require the exact count and find the sender.
- **A check made at the start is made again where its result is used later.** The channel checked a
  repo's account once; a cached file list, a long poll, a token refresh, a re-login and a shell scan
  all sent after the map or the profile could have changed. For each guard, list what sends without
  passing it.
- **Recovery that creates something looks again after the call.** A lost session was registered again
  with no look at whether it had ended meanwhile, and a watcher that was replaced recorded that only
  on the path where nothing else failed.
- **A command written to run later names the binary that wrote it.** The channel hooks said `ca`, and
  an older `ca` first on PATH ran them with no channel commands. Hooks exit 0, so nothing said so.
- **A test of "same file" needs two paths to one file.** It passed equal strings, so plain string
  comparison passed it too. Also, do not hide a program by dropping PATH directories: `git` may share
  one. Give the program under test a name nothing else has (`App.Exe`).
- **A comment that says where a value goes is checked against every branch that reads it.** `Options.Executable`
  "writes it into hooks" was false when PATH finds the binary under its invoked name (Copilot, #50).
- **cobra reads nil args as `os.Args[1:]`.** An API that takes argv turns nil into an empty slice, and a test passes nil (#50).
- **An invariant in a field comment is enforced by the constructor, or removed.** `Version` was documented
  without a leading `v` and accepted one (#50).
- **A new field read from a response is tested by decoding JSON.** A test that builds the struct directly passes with a misspelled tag, and an optional field then stays empty without an error.
- **A `<placeholder>` in help text renders as an HTML tag in the generated Markdown.** `<repoKey>` vanished from the reference page (Copilot, #55). Write an inline-code example, such as `repo:github.com/acme/app`, and regenerate `docs/reference/`.
- **A check on flags does not see `--data`, and a one-flag group does not see a blank.** `exclusive` and
  `atLeastOne` read the flags, so `teams members remove` sent a blank id, or two ids, after a question that named
  the wrong thing. When a question names a body field, check the merged body first, and test a blank flag, a null
  and both ids.
- **A value stored from a hook's input is stored after the account check, not before it.** A session name from another
  account's repo was cached although the event itself was refused, and a later event would have sent it (Copilot, #66).
- **Two calls that both write a server value and then record it locally need one lock around both steps.** The server
  and the cache can otherwise finish in different orders, and the cache says "done" for a value the server replaced (Copilot, #66).
