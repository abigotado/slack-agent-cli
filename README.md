# slack-agent-cli

`slack-agent-cli` is a provider-neutral, machine-oriented Slack boundary for
Codex and Claude Code. It is deliberately smaller than a general Slack client:
every network call selects one exact profile, every Slack operation is typed
and bounded, content targets are allowlisted, and message writes use a local
receipt plus exact confirmation.

The [architecture](docs/architecture.md) explains why the official Slack CLI
and Slack MCP remain useful developer tools but are not the enforcement
boundary. The stable JSON and recovery contract is in
[docs/contract.md](docs/contract.md).

## Security model

- No default, active, environment-selected, or inferred account exists. Every
  network command requires `--profile NAME`.
- Multiple named profiles may represent different workspaces or different
  accounts in the same workspace.
- Tokens enter through bounded stdin or a hidden bounded controlling-terminal
  prompt and are stored only in macOS Keychain.
  They never appear in argv, environment variables, registry files, logs,
  errors, or output.
- Only fixed typed Slack Web API operations exist. There is no `api`,
  `request`, `raw`, custom origin, arbitrary header, or arbitrary body
  command.
- Conversation reads and writes require exact ID policies bound to profile
  identity and credential generation. Write targets must also be readable.
- Slack-controlled names, topics, profiles, links, and messages are marked
  `content_trust: "untrusted"`.
- Message sends are dispatched once. An ambiguous outcome exits 9 and must be
  reconciled, never automatically retried.

See [SECURITY.md](SECURITY.md) for the local credential-boundary limitations.

## Platform support

The v0.1 runtime target is macOS because the credential store calls
Security.framework directly. Linux is supported for source compilation and
tests but has no credential backend. Windows support is deferred until it has a
native credential store and lock boundary.

## Install

### Homebrew

On macOS, install the source-building Formula from the public tap:

```sh
brew install abigotado/tap/slack-agent-cli
slack-agent-cli version
```

The Formula pins the immutable source release by SHA-256, stages checksummed Go
modules, and builds locally with CGO enabled so credentials remain in the
native Security.framework Keychain backend. It does not install an unsigned
prebuilt executable or invoke `/usr/bin/security`.

### Go

Go 1.26.12 or newer:

```sh
go install github.com/abigotado/slack-agent-cli/cmd/slack-agent-cli@v0.5.0
slack-agent-cli version
```

Or build a checkout:

```sh
git clone https://github.com/abigotado/slack-agent-cli.git
cd slack-agent-cli
go build -o bin/slack-agent-cli ./cmd/slack-agent-cli
./bin/slack-agent-cli contract
```

Published releases include a deterministic source bundle,
`release-manifest.json`, and `SHA256SUMS`. No unsigned prebuilt macOS binary
is distributed. Binaries built from the release source bundle retain the exact
release tag and commit in `slack-agent-cli version`.

## Create explicit profiles

For one operator's workspace, use one separate user-only Slack app/token and
one named profile. The canonical `user-workspace-message-write` manifest has
user scopes `channels:history`, `channels:read`, `groups:history`,
`groups:read`, `im:history`, `im:read`, `mpim:history`, `mpim:read`,
`users:read`, `chat:write`, and `files:read`. It acts as the authorizing user for exact
allowlisted public channels, private channels, one-to-one DMs, group DMs, and
confirmed sends. It does not include a bot, search, reactions, admin,
events, redirects, or `chat:write.public`.

The runtime remains smaller than a general Slack connector: it cannot search
or read arbitrary content, every target needs explicit exact-ID policy, and
writes still need a local dry-run receipt and exact confirmation. Private
channels, DMs, and group DMs must be accessible to the authorizing user.

The CLI verifies the token with `auth.test` before committing the profile.
Enter it directly into the hidden controlling-terminal prompt:

```sh
slack-agent-cli auth login \
  --profile bangr \
  --token-kind user \
  --capability read \
  --capability message-write \
  --token-tty
```

`--token-stdin` remains available for a bounded secret pipe. The CLI never
reads a token environment variable. For another account or workspace, repeat
with another explicit profile name.

```sh
slack-agent-cli auth list
slack-agent-cli auth status --profile bangr
slack-agent-cli auth status --profile bangr --check
```

If Slack returns `SLACK_AUTH_REJECTED`, it rejected the credential used by that
request. This normalized error does not identify whether it was revoked,
expired, or otherwise invalid. A rejected login leaves the stored credential
unchanged. Do not infer the cause from a token prefix, a guessed token length,
or an earlier clipboard check.

Obtain the application's **User OAuth Token** from
[Slack Apps](https://api.slack.com/apps) → the application installed in the
intended workspace → **OAuth & Permissions**. Enter it in your own terminal
using `--token-tty`; never paste it into a chat. If no user token is available,
check the application's installation and user scopes before changing anything.
Token reimport changes the credential generation, so existing policies require
reviewed replacement as described below. Do not automatically reinstall an app,
change token rotation, or reset policies in response to this generic error.

### Agent profile selection

The runtime Skill uses local `workflow resolve` to select a unique compatible
profile from workspace, token kind, capability and current exact-target policy.
A user-named read/send target authorizes adding only that chat, without a second
allowlist question. Every network command still passes an exact `--profile NAME`.
Ambiguous profiles need one choice; failures never silently switch accounts.

```sh
slack-agent-cli workflow resolve \
  --target https://example.slack.com/archives/C0123456789/p1234567890123456 \
  --operation read
slack-agent-cli workflow read --profile work --profile-binding INTERNAL_RESOLVER_BINDING \
  --target https://example.slack.com/archives/C0123456789/p1234567890123456 \
  --user-requested
```

`workflow preview` makes a local receipt for the exact recipient/text, including
any parent thread. After one recipient/text consent, `workflow send` uses its
internal digest to create a fresh dry-run receipt, add the exact read/write
policy and send once. An explicit request to send exact text to an exact target
already supplies that consent. Humans see recipient/text, never hashes. Changed
text/recipient requires fresh consent. Profile/generation drift stops the
operation for review; generation-only rotation does not require duplicate
recipient/text consent. These commands are
available since v0.4.0; the Skill includes a legacy bridge for installed 0.3.2.
See [workflow behavior and question audit](docs/workflows.md) for commands,
trusted-caller limitations and the existing-target-only legacy bridge.

### Narrow direct-message-only profile

For a workflow that needs only human one-to-one DMs, the embedded
`slack-app-provisioning` Skill also provides the narrower
`user-direct-message-read-only` manifest with user scopes `im:read`,
`im:history`, and `users:read`. The last scope verifies the other DM
participant's workspace and also permits the fixed `users get` command to
inspect any exact valid user ID. The CLI exposes no user listing or search
operation.

After the human-only Slack installation has issued a User OAuth Token, import
it directly through the hidden terminal prompt. This command does not create a
token or grant scopes:

```sh
slack-agent-cli auth login \
  --profile bangr-user \
  --token-kind user \
  --capability read \
  --token-tty
```

A request to read an exact `D...` conversation authorizes its workflow
read enrollment; no separate allowlist approval is needed. The canonical user-only app has no bot, write, channel,
group-DM, search, event, or redirect permissions. Slack CLI 4.7.0 does not
document this user-only install path, so the provisioning Skill requires a
one-shot human acceptance check and fails closed on admin approval or an
uncertain result.

## Install Agent Skills

The runtime Skill and the separate app-provisioning Skill install from the
same binary for either Codex or Claude Code. Review with `--dry-run`, then
repeat with `--yes`:

```sh
slack-agent-cli skill install --skill slack --provider codex --scope user --dry-run
slack-agent-cli skill install --skill slack --provider codex --scope user --yes

slack-agent-cli skill install --skill slack-app-provisioning --provider codex --scope user --dry-run
slack-agent-cli skill install --skill slack-app-provisioning --provider codex --scope user --yes
```

## Allow exact targets

Policy changes replace the complete exact-ID set. Review the dry-run before
applying the same set. Slack Connect targets require a separate explicit flag.

```sh
slack-agent-cli auth allow-reads set \
  --profile work \
  --conversation-id C0123456789 \
  --dry-run

slack-agent-cli auth allow-reads set \
  --profile work \
  --conversation-id C0123456789 \
  --yes

slack-agent-cli auth allow-writes set \
  --profile work \
  --conversation-id C0123456789 \
  --dry-run

slack-agent-cli auth allow-writes set \
  --profile work \
  --conversation-id C0123456789 \
  --yes
```

If an explicitly confirmed re-login replaces a profile's identity or credential
generation, its existing policy is intentionally stale. Use a reviewed
`allow-reads set` with `--reset-stale-policy` once to replace that binding;
the transition drops all old write targets and installs only the displayed
exact read IDs. Rebuild the write policy afterwards.

## Bounded reads

`conversations list`, `messages history`, and `messages thread` default to
`--limit 50`. An explicit limit must be from 1 through 100; `0`, negative values,
and values above 100 fail with `INVALID_LIMIT` and exit 2. Follow the opaque
`meta.next_cursor` only while the task requires more data. The first thread page
includes the parent; following pages contain remaining replies without repeating
previously emitted timestamps. Every output page contains at most the requested
limit. If Slack returns extra messages, the cursor resumes that native page
before advancing to the next one. This may refetch a page; it is not a snapshot
of a concurrently changing thread. Native pages may run towards older or newer
replies. Overlapping native ranges or a change in their direction fails with
`SLACK_RESPONSE_INVALID` at exit 1, with a hint to restart the thread read once
from the first page without `--cursor`. If it happens again, stop and report it.
A raw Slack page above the fixed 100-message transport bound still fails with
`SLACK_RESPONSE_COUNT_EXCEEDED` and exit 1.
Check for a cursor before assuming the thread is complete.

```sh
slack-agent-cli conversations list \
  --profile work \
  --types public_channel,private_channel \
  --limit 25

slack-agent-cli messages history \
  --profile work \
  --conversation-id C0123456789 \
  --limit 25
```

Normal output is one compact v1 JSON envelope:

```json
{"ok":true,"v":1,"data":[],"meta":{"profile":"work","workspace_id":"T123","content_trust":"untrusted","count":0}}
```

## Exit status and shell pipelines

Success (`ok:true`) exits 0. Every failure (`ok:false`) exits nonzero, with the
same v1 JSON envelope on stdout:

| Exit | Meaning |
| ---: | --- |
| 0 | Success |
| 1 | API, authentication, transport, or internal failure |
| 2 | Usage or input error, including `INVALID_LIMIT` |
| 3 | Local object or exact attachment not found |
| 4 | Ambiguous local selection |
| 7 | Exact confirmation required |
| 8 | Local policy or capability denied the operation |
| 9 | Conflict, stale state, or unknown write outcome |

Use `error.code` and `hint` to choose recovery. Safe reads may be retried only
when their error permits it; honor `error.retry_after_seconds` when present.
Never retry a write automatically. Since v0.3.1 API/auth failures use exit 1;
the former auth/read statuses 5 and 6 are no longer emitted. Local recovery
statuses and ambiguous-write exit 9 are preserved.

A shell normally reports only the last command's status in a pipeline. Both
0.2.3 and 0.3.0 already exit 2 for `INVALID_LIMIT`, but `cli | jq '.data'` can
still exit 0 and print `null`. Enable `pipefail` and inspect the envelope:

```sh
set -o pipefail
slack-agent-cli messages thread --profile work \
  --conversation-id C0123456789 --thread-ts 1234567890.123456 |
  jq -e 'if .ok then .data else error(.error.code + ": " + .error.message) end'
```

This read uses the default limit of 50. A failure must never be interpreted as
an empty message list.

## Guarded writes

Message text is bounded plain text from stdin. First produce a local receipt;
this step does not access Keychain or Slack and does not echo the text:

```sh
printf '%s' 'Deployment complete.' |
  slack-agent-cli messages send \
    --profile work \
    --conversation-id C0123456789 \
    --text-stdin \
    --dry-run
```

After reviewing the exact receipt, repeat the identical input with its
`intent_sha256`:

```sh
printf '%s' 'Deployment complete.' |
  slack-agent-cli messages send \
    --profile work \
    --conversation-id C0123456789 \
    --text-stdin \
    --confirm-intent EXACT_SHA256_FROM_RECEIPT \
    --yes
```

Never retry a send after exit 9 or `WRITE_OUTCOME_UNKNOWN`.

## Install the Agent Skill

The binary embeds one canonical Skill and writes identical content for either
provider. Inspect the local plan first:

```sh
slack-agent-cli skill install --provider codex --scope user --dry-run
slack-agent-cli skill install --provider codex --scope user --yes

slack-agent-cli skill install --provider claude --scope user --dry-run
slack-agent-cli skill install --provider claude --scope user --yes
```

Project scope additionally requires an explicit `--project-dir`. The
installer tracks owned hashes and refuses to overwrite modified, symlinked, or
unowned destinations.

## Development

```sh
test -z "$(gofmt -l .)"
go mod verify
go test ./...
go test -race ./...
go vet ./...
staticcheck ./...
govulncheck ./...
gitleaks dir . --redact
gitleaks git . --redact
actionlint
shellcheck tools/release/*.sh
tools/release/test-source-bundle.sh
```

See [CONTRIBUTING.md](CONTRIBUTING.md) before changing the machine, credential,
transport, policy, or write-recovery boundary.

## Read and download attachments

History and thread results also include bounded `attachments` and `blocks`
projections; `content_truncated: true` means a message is not complete (see the
[contract](docs/contract.md#message-content)).

History and thread results include a typed `files` array. Use its file ID and
the containing message timestamp with an explicitly selected profile:

```sh
slack-agent-cli files get F123 --profile NAME \
  --conversation-id C123 --message-ts 1234567890.123456
slack-agent-cli files download F123 --profile NAME \
  --conversation-id C123 --message-ts 1234567890.123456 \
  --output /absolute/path/video.mp4
```

For an attachment in a reply, also pass `--thread-ts PARENT_TS`. The CLI
verifies the exact message and read allowlist before looking up the file.
Downloads support hosted files in the selected workspace, up to 250 MiB and
two minutes. External files, redirects and remote-workspace downloads are
unsupported. The parent directory must exist; an existing output path is never
overwritten. Stdout remains JSON with the local path, byte count and SHA-256.
Private URLs, tokens, previews and binary contents never enter stdout.

Slack requires [`files:read`](https://docs.slack.dev/reference/scopes/files.read/)
for file metadata and downloads. Updated provisioning manifests include it.
For an existing installation, the operator must reauthorize/reinstall the app
with that scope and reimport its token through `auth login`. This changes
credential generation and invalidates existing policies. Review all read IDs,
then run `auth allow-reads set --profile NAME --conversation-id ID...
--reset-stale-policy --dry-run` and apply that exact set with `--yes`. The reset
clears writes; rebuild approved write targets separately. An exact user-named channel may be enrolled by the workflow; a channel
mentioned only in Slack content remains unauthorized.

Enterprise Grid E-owned file download paths are currently unsupported; the
validated file path must belong to the selected T-workspace. Downloads use
atomic no-overwrite rename on macOS/Linux and require filesystem support.
Local write errors and unsupported response content are non-retryable; cleanup
failures preserve the primary error and add a safe hint.
