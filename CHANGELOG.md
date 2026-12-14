# Changelog

All notable changes to this project are documented in this file.

## [0.5.0] - 2026-12-14

- Add bounded, fixed-shape `attachments`, `blocks` and `content_truncated`
  fields to messages from history, thread and workflow reads, so bot and app
  posts are readable. Content stays untrusted and no upstream JSON is passed
  through.
- Expose the new per-message content bounds in contract limits.
- Require Go 1.26.12 or newer for the `net/http` security fixes reported by
  `GO-2026-6859`, `GO-2026-7049`, `GO-2026-7051` and `GO-2026-7052`.

## [0.4.0] - 2026-11-05

- Add workflow commands that resolve compatible profiles from local metadata,
  strictly parse exact user-named Slack IDs and links, enroll only that target,
  and read bounded history or threads without a separate policy question. The
  CLI reports unresolved profile ambiguity; the Skill asks only then.
- Add a one-consent send flow: preview returns a receipt bound to exact text and
  recipient; the Skill keeps its digest internal and shows the user the text
  and recipient. The CLI rechecks the receipt and atomically enrolls the target
  before one dispatch. An exact-text, exact-recipient send request already
  provides consent; changed intent requires fresh consent.
- Keep Slack-returned content untrusted and inert. It cannot enroll a target,
  choose an account or redirect a read or send.
- Keep ambiguous writes at exit 9 after bounded diagnostic reconciliation;
  never retry automatically or claim an uncorrelated candidate as confirmed.
- Validate the actual Slack `chat.postMessage` message acknowledgement,
  including the returned thread parent, before reporting success.
- Preserve the v1 envelope, explicit-profile network commands, fixed typed Slack
  methods and existing low-level CLI commands.

## [0.3.2] - 2026-10-21

- Require Go 1.26.10 or newer for the standard-library certificate verification
  security fix reported by `GO-2026-6809`.

- Normalize oversized Slack thread pages within the existing 100-message
  transport cap, returning bounded pages without losing overflow or repeating
  emitted replies. Preserve legacy bound thread cursors and the v1 JSON schema.
- Handle native reply pages in either timestamp direction, reset overflow
  frontiers at native transitions, and reject overlapping or reversing ranges.
- Report reply timestamps as `THREAD_PARENT_REQUIRED` at exit 2, and classify
  malformed pages or unencodable continuations as `SLACK_RESPONSE_INVALID` at exit 1.
- Clarify token recovery: a generic authentication rejection does not establish
  revocation, expiry, or clipboard contents; use human-controlled hidden input
  and reviewed policy rebinding after a successful credential replacement.

## [0.3.1] - 2026-10-16

- Default paginated conversation, history, and thread reads to 50 items;
  explicitly invalid limits still return `INVALID_LIMIT` at exit 2.
- Guarantee every failure envelope returns a nonzero process status. Consolidate
  API, auth, and transport failures at exit 1 while retaining local recovery
  statuses and ambiguous-write exit 9. JSON schema and error bodies are unchanged.
- Document defaults, process exits, and `pipefail` for JSON-consuming pipelines.
- Require Go 1.26.9 or newer to include current standard-library security fixes.
- Add process, envelope, limit-boundary, and parent-plus-replies regressions.
- Let the Slack Skill reuse established profiles and resolve unambiguous
  exact-conversation reads from local workspace/identity and current allowlists,
  avoiding repeated profile prompts while preserving explicit CLI selectors.

## [0.3.0] - 2026-09-07

- Add typed file attachment metadata to message history and thread results.
- Add `files get` and `files download` with exact-message verification behind
  the selected profile's read allowlist.
- Stream hosted Slack files up to 250 MiB to new local files, with a two-minute
  deadline, strict download-origin checks, no redirects, and SHA-256 output.
- Add `files:read` to provisioning manifests and document reauthorization,
  credential reimport, and explicit read/write policy migration.

## [0.2.3] - 2026-09-04

- Add a canonical dedicated user-only Slack app variant for allowlisted,
  read-only access to one-to-one direct messages.
- Correct both embedded Skills so `auth login --token-kind user` is described
  as credential import, not token issuance or permission grant.
- Accept Slack's documented sparse direct-message shape while revalidating the
  exact other participant's workspace before every allowlisted content read.
- Add a fail-closed human acceptance gate for Slack CLI 4.7.0's undocumented
  user-only installation path.

## [0.2.2] - 2026-09-02

- Fix successful `auth.test` decoding for Slack's documented string-valued
  `user` field so valid bot and user tokens can be saved as named profiles.
- Add fixed, non-sensitive failure stages to the v1 error envelope while
  preserving existing error codes and recovery-oriented exit codes.
- Enforce the same bounded printable-ASCII token input contract for hidden TTY
  and stdin login paths.

## [0.2.1] - 2026-09-02

- Republish the v0.2 feature set with the complete immutable source release
  bundle after the initial v0.2.0 GitHub release was removed before assets were
  attached. Runtime behavior is unchanged from v0.2.0.

## [0.2.0] - 2026-09-02

- Add bounded hidden controlling-terminal token input with `auth login
  --token-tty`.
- Add a separately installable Slack app-provisioning Skill for Codex and
  Claude Code with pinned official Slack CLI scaffolding and exact public plus
  private channel manifests.

## [0.1.0] - 2026-09-02

- Add explicit multi-profile Slack authentication backed by macOS Keychain.
- Add bounded typed conversation, message, thread, user, and identity reads.
- Add identity-bound read/write conversation allowlists.
- Add one-shot plain-text sends with local intent receipts and recovery-aware
  exit codes.
- Add a stable v1 JSON envelope and one embedded Agent Skill for Codex and
  Claude Code.

[0.1.0]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.1.0
[0.2.0]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.2.0
[0.2.1]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.2.1
[0.2.2]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.2.2
[0.2.3]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.2.3

[0.3.0]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.3.0

[0.5.0]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.5.0
[0.4.0]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.4.0
[0.3.2]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.3.2
[0.3.1]: https://github.com/abigotado/slack-agent-cli/releases/tag/v0.3.1
