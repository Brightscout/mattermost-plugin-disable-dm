# Compatibility report

## Tested

| Component | Version | Result |
|---|---|---|
| Mattermost Team Edition, official Linux AMD64 build | 11.7.0 (`a9e574a8`) | All integration tests pass |
| PostgreSQL | 17.12 | Used for those tests |
| Google Chrome, headless | Installed version | Member and administrator screens checked |

## Not tested

- **Your Docker Compose deployment.** The tests used the official server binary, not the container.
- **Desktop and mobile apps.** They use the REST API that the tests cover, so rules are enforced. The
  desktop app shows the web interface. The mobile apps cannot run plugin interfaces, so the message box
  stays visible there. After a blocked attempt the message is marked as failed, and the plugin posts
  the reason in the channel, visible only to that person.
- **Other Mattermost versions**, including later 11.7 patch releases.
- **Other plugins**, such as Calls, Boards and Playbooks, running alongside this one.
- **High availability clusters**, which need a license. Permission changes would not reach other nodes
  until they restart.

## Dependencies

| Component | Before | Now |
|---|---|---|
| Go | 1.11 or 1.12 | 1.26.12. Mattermost 11.7.0 uses 1.25, which no longer gets security fixes. The plugin runs as its own process, so the versions need not match |
| Mattermost plugin API | `mattermost-server` 5.8 through Glide | `mattermost/server/public` v0.3.1 through Go modules |
| Web app | None | TypeScript and esbuild, for building only. React comes from Mattermost |

Version 0.3.1 of the plugin API was released just before 11.7.0, and everything in it exists there.

## Features that need a license

These do not exist on Team Edition, confirmed in the 11.7.0 source:

| Feature | If you add a license |
|---|---|
| Scheduled posts | Checked when they are sent, by the same hook as other posts |
| Burn-on-read messages (Enterprise Advanced) | **Bypass this plugin.** Mattermost does not call the hook for them. Turn them off |
| Moving threads | Checked against the original authors, not the person moving the thread |
| Channel bookmarks | Not checked |

## After a Mattermost upgrade

Run the integration tests on the new version first. Rules use stable, documented hooks. The read-only
notice and the hidden **Message** button rely on the web app's markup, because Mattermost has no plugin
API for them. If that markup changes, the message box may reappear, but posts are still rejected.
