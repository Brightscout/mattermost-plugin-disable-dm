# Security report

For version 1.0.0 on Mattermost Team Edition 11.7.0. This is a self-assessment by the plugin's
developer, based on tests and on reading the Mattermost source. It is not an independent audit.

## Summary

Every ordinary way to post, reply, edit or upload is checked on the server and was tested against a
real server. Some side channels remain that no plugin can close. The most important is the first gap
below, which you can close in your reverse proxy.

## Known gaps

### 1. Channel headers can be changed through one API call

`PUT /api/v4/channels/{id}` changes a conversation's header or purpose without notifying plugins. Two
members who know the API could exchange short texts through the header of their direct message. In
read-only channels the same applies to members allowed to manage channel settings. Confirmed by
`TestKnownGapChannelPut`.

The usual way to change a header, used by the web app, is caught and reversed.

**Fix:** block the call in your reverse proxy. The 11.7.0 web app does not use it, but a mobile app or
integration might, so test first. For nginx, place this **inside** the existing `location` block that
handles `/api/v4/`. It was tested on a local nginx, but not with your configuration:

```nginx
set $block_channel_put "";
if ($request_method = PUT) { set $block_channel_put "M"; }
if ($uri ~ "^/api/v4/channels/[a-z0-9]+/?$") { set $block_channel_put "${block_channel_put}C"; }
if ($block_channel_put = "MC") { return 403; }
```

### 2. Nothing is enforced while the plugin is stopped

If the plugin is disabled, removed, restarting or has crashed, Mattermost allows posts. This is how
Mattermost treats every plugin. Watch for `com.bitit.member-permissions` errors in the server log.

### 3. Voice calls

The Calls plugin has its own rules, and this plugin was not tested with it. If members must not talk
privately, disable Calls or test it first.

### 4. Imports

Team Admins can import Slack exports, which creates posts without calling plugins. System Admins can do
the same with bulk imports. Give the Team Admin role only to people you trust.

### 5. Signals other than messages

Members can still open an empty conversation, react with emoji to existing messages, delete their own
messages, and set a custom status or profile text. None of these can be intercepted beforehand.

### 6. Licensed features

If you ever add a license, turn off burn-on-read messages. See the
[compatibility report](COMPATIBILITY.md#features-that-need-a-license).

## What was tested

| Threat | Protection | Result |
|---|---|---|
| Posting through the REST API instead of the app | Checked in server hooks | Blocked |
| Reusing an old conversation after permission is revoked | Checked for every message | Blocked |
| Hiding text in an edit, pin, restored version or thread reply | Update hook | Blocked |
| Posting as someone else, or faking a system message or webhook | Mattermost sets the author and refuses system types | Blocked |
| Relaying through a member's webhook, bot or slash command | Evaluated as their owner | Blocked |
| Regular or privileged member calling the admin API | System Admin role checked on every request | 403 |
| Forged identity header, or a request from another plugin | Header set by Mattermost; plugin requests refused | 401 / 403 |
| Cross-site request with an administrator's cookie | Mattermost's CSRF check | 401 |
| Finding out whether a private channel exists | Same answer as for a missing channel | 404 |
| Invalid, oversized or unknown input | Strict validation and limits | 400 |
| Two administrators saving at once | Compare-and-set | Both kept |
| Failed lookup, damaged policy or internal error | Reject | Blocked |

The cases for other plugins, damaged data and failed lookups use unit tests. The rest ran on a real
server. The Go race detector found no data races.

## Data

- Stored: user and channel IDs, settings and the audit log. No message content, names or emails.
- The plugin sends nothing outside Mattermost and has no telemetry.
- The admin API's audit log and exports contain user IDs. Treat exported files as confidential.
- When a check fails, the server log records the user and channel IDs, never the message.

## Dependency scan

- npm: no known vulnerabilities. The packages are used only for building.
- Go: `govulncheck` finds no known vulnerabilities in the final executable, built with Go 1.26.12 and
  updated libraries. Rebuild with current versions from time to time.

## Recommendation

Version 11.7.0 is not the latest 11.7 release: 11.7.18 is available. Patch releases usually include
security fixes, so plan an upgrade and run the integration tests on that version first.
