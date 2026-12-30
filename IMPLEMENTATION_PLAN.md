# Implementation Plan: BITIT Member Permissions

Target: Mattermost Team Edition 11.7.0. Plugin ID: `com.bitit.member-permissions`.

This plan was written before implementation, from the original repository and the
Mattermost source at tag `v11.7.0` (commit `a9e574a8`).

## 1. Repository inspection

| Area | Found | Decision |
|---|---|---|
| Backend | 126 lines of Go, one hook (`MessageWillBePosted`), two global switches | Replace. Global rules conflict with per-user rules |
| Frontend | None | New React + TypeScript bundle |
| Dependencies | Glide, `mattermost-server` 5.8 (2019), no `go.mod` | Go modules, `mattermost/server/public` v0.3.1 |
| Build | Makefile using `gox` and `golint`, for three platforms | New Makefile, Linux AMD64 only, one package |
| CI | Go 1.11, refers to a `webapp/` that did not exist | Updated to the new build |
| Tests | None | Unit tests and integration tests against a real 11.7.0 server |
| License | MIT, Brightscout | Kept, with attribution |

`server/public` v0.3.1 (April 2026) was tagged just before 11.7.0 (May 2026). Its plugin API is a
subset of the one in 11.7.0, so nothing the plugin compiles against can be missing on the server.

## 2. How 11.7.0 handles posts

Everything users and integrations post goes through `App.CreatePost`, which calls
`MessageWillBePosted`. That covers REST, web, desktop, mobile, thread replies, forwarded messages,
scheduled posts, slash commands, webhooks, bots and other plugins. Edits, pins and version restores
go through `App.UpdatePost`, which calls `MessageWillBeUpdated`. Uploads call `FileWillBeUploaded`.

Paths that do not reach these hooks:

| Path | Reachable on Team Edition? | Handling |
|---|---|---|
| Burn-on-read posts (`CreatePost` skips the hook) | No, needs an Enterprise Advanced license | Tested; documented |
| Channel header through `PATCH /channels/{id}` | Yes, but it posts a system message that reaches the hook | Reject the message and restore the old value |
| Channel header or purpose through `PUT /channels/{id}` | Yes, silently | **Cannot be hooked.** Documented, with a proxy workaround |
| Slack import | Team Admins | Cannot be hooked. Documented |
| Bulk import, `mmctl`, direct database access | Server operators | Out of scope |
| Emoji reactions | Yes, only an after-the-fact hook exists | Not a post. Documented |
| Voice calls (Calls plugin) | Yes | Separate plugin. Documented |
| Opening an empty DM | Yes, no hook before creation | Harmless: no message can be sent in it |

If the plugin is disabled or its process has crashed, the server skips its hooks and posts are
allowed. This is how Mattermost treats every plugin and cannot be changed from inside one. The
plugin recovers from its own panics and rejects the operation.

## 3. Permission model

Each account has one class, always computed on the server:

1. **Administrator**: an active account with the `system_admin` role.
2. **Privileged**: its user ID has "Allow Member Direct Messages".
3. **Service**: a bot owned by the server, a plugin, an administrator or a privileged member.
4. **Regular**: everyone else, including guests and bots owned by regular members.

The specification does not mention bots. Service bots do not count as members, so notifications from
Playbooks, Boards and similar keep working. A regular member's own bot counts as regular, so it
cannot be used to relay messages.

| Channel | Rule |
|---|---|
| Any | An administrator is always allowed |
| DM | Denied when both people are regular. Notes to self are allowed |
| Group message | Denied when two or more participants are regular, whoever sends |
| Channel, normal | Allowed |
| Channel, restricted members | Denied when the author is on the restricted list |
| Channel, read-only | Denied unless the author is on the authorized list |

Bots get no exemption in channels: a bot needs explicit authorization in a read-only channel.
Webhooks are evaluated as the member who created them. Join and leave messages are allowed.

If the policy, account or channel cannot be read, the action is rejected.

**Edits.** The person making the edit must be allowed to post. The exception is a button on an
integration's post (such as a poll): the clicker cannot edit that post natively, so the update
belongs to the integration and is evaluated as the post's author.

## 4. Storage

One JSON document in the plugin KV store (`policy`), with a schema version and revision:

- Every change is a compare-and-set. On conflict it is re-read and re-applied, so concurrent
  changes are not lost. Bulk changes are atomic.
- The document is cached in memory and replaced on each write, so changes apply to the next message.
- After a storage error the cache is dropped. Until the policy loads again, members are blocked.

Audit records are stored in numbered segments of 200, keeping the latest 50 (10,000 records).

**Mode transitions.** Both lists are kept when the mode changes; only the list for the current mode is
used. A member is never on both lists: adding to one removes from the other. Restricting a member in
a normal-mode channel switches it to restricted members mode, so the restriction takes effect.
"Restore defaults" removes the channel's mode and both lists.

## 5. Interfaces

- **Admin API** `/plugins/com.bitit.member-permissions/api/v1/admin/...`: checked for System Admin on
  every request, from the user ID set by the server.
- **Member API** `/api/v1/me/...`: returns only the caller's own effective permissions.
- **Admin UI**: one custom setting on the plugin's System Console page, with four tabs. User and channel
  lists come from Mattermost's own REST API under the administrator's session.
- **Member UI**: a read-only notice in place of the composer, "Message" hidden in profile popovers,
  and early rejection of posts, edits and uploads. The composer and popover have no official plugin
  hook, so this uses their DOM and may need adjusting after upgrades. Enforcement does not depend on it.

## 6. Phases

1. Inspection and compatibility: this document
2. Permission model: `server/policy`
3. Storage and audit: `server/store`
4. DM and group message enforcement: `server/permissions`, hooks
5. Channel restrictions
6. Read-only mode
7. Admin API and UI
8. Member UI
9. Integration and security tests on a real 11.7.0 server
10. Packaging and documentation

No Mattermost core changes are needed for the main requirements. The gaps in section 2 would need
them, and are not attempted.
