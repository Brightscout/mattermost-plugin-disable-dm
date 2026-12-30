# Requirements matrix

**Support:** *Full*, *Partial* or *Core* (needs changes to Mattermost itself).

**Tests:** *I* = integration test on a real 11.7.0 Team Edition server, *U* = unit test, *B* = checked in a
real browser with a one-off script that is not in this repository, *S* = confirmed only by reading the
11.7.0 source, *–* = not tested.

## 1 and 2. Direct messages

| Requirement | Support | Status and enforcement | Tests |
|---|---|---|---|
| Member to member blocked; all other combinations in the matrix allowed | Full | `MessageWillBePosted` | I, U |
| Existing conversations cannot be used | Full | Same hook, checked for every message | I, U |
| Members can reply to System Admins and privileged members | Full | Same hook | I, U |
| Group messages with two or more regular members blocked | Full | Same hook, all participants checked | I, U |
| System Admins unrestricted, including in group messages | Full | Role read from the server each time | I, U |
| New members covered automatically | Full | Rules are the default, nothing is set per member | I |
| Grant and revoke for specific members, stored by user ID | Full | Admin API and policy document | I, U, B |
| Changes immediate, no restart | Full | Cache replaced on each write | I, U |
| No private communication by any route | Partial | See the gaps in the [security report](docs/SECURITY_REPORT.md#known-gaps) | I |

## 3 and 4. Channels

| Requirement | Support | Status and enforcement | Tests |
|---|---|---|---|
| Normal, restricted members and read-only modes, public and private | Full | `MessageWillBePosted` | I, U |
| Posts and thread replies blocked | Full | Same hook | I, U |
| Edits, version restores and pins blocked | Full | `MessageWillBeUpdated` | I, U |
| Uploads blocked, including resumable ones | Full | `FileWillBeUploaded` | I, U |
| Forwarding blocked | Full | A forwarded message is an ordinary post containing a link | I |
| Scheduled posts blocked | Full | Not available on Team Edition. With a license they reach the same hook | S |
| Reading, search and mentions unaffected | Full | Not touched | I |
| Viewing attachments unaffected | Full | Not touched | – |
| Applies only to the chosen member and channel | Full | Policy is per channel | I, U |
| System Admins exempt | Full | Role read from the server | I, U |
| New members of a read-only channel cannot post | Full | Authorization is opt-in | I, U |
| No access granted beyond native permissions | Full | The plugin can only reject | I |
| Webhooks, slash commands and bots cannot bypass | Full | Same hook. Webhooks count as their creator | I, U |

## 5. Administration

| Requirement | Support | Status and enforcement | Tests |
|---|---|---|---|
| Page under Plugins > BITIT Member Permissions, System Admins only | Full | Custom setting, admin API | I, B |
| Enable or disable; five feature switches | Full | Mattermost's own switch, plus General tab | U; page B |
| Searchable, paginated user list with all requested columns | Full | Users tab. Search shows up to 100 matches | B |
| Searchable, paginated channel list with all requested columns | Full | Channels tab. Lists show counts; names are under **Members** | B |
| Change mode, restrict, authorize, remove, restore defaults | Full | Channels tab and admin API | I, U; partly B |
| Bulk changes | Full | Up to 200 users or channels at once, all or nothing | U; buttons – |
| Audit log with all requested fields, no message content | Full | Audit log tab | I, U, B |

## 6. Member interface

| Requirement | Support | Status and enforcement | Tests |
|---|---|---|---|
| Composer, attachments and thread replies replaced by a notice | Partial | No plugin API for this, so it depends on page markup. Not possible in mobile apps | B |
| "Message" hidden in the profile popover | Partial | Same | B |
| Hidden in other places, such as the new direct message dialog | Core | Not done. The conversation opens with a notice | – |
| Clear error for blocked attempts | Full | Early check in the web app; server message everywhere | I; web check U |

## 7 and 8. Enforcement

| Requirement | Support | Status and enforcement | Tests |
|---|---|---|---|
| Central service with the requested functions | Full | `server/permissions` | U |
| Same rules for web, desktop, mobile and REST | Full | All use the REST API and server hooks | I (REST), B (web) |
| Client-supplied IDs, roles and flags not trusted | Full | Session identity set by Mattermost | I, U |
| Reject if information cannot be retrieved | Partial | Yes while the plugin runs. If it is stopped or crashes, Mattermost allows posts | U |
| Evaluation order | Full | Same outcome. The admin check runs only when a rule would block, to save lookups | U |
| Channel header and purpose cannot carry messages | Partial | `PATCH` reverted; `PUT` cannot be intercepted | I |

## 9. Storage

| Requirement | Support | Status and enforcement | Tests |
|---|---|---|---|
| Plugin KV storage, schema version, no direct table changes | Full | `server/store` | U |
| Survives server restart | Full | Stored in the database | Checked by hand; plugin restart I |
| Survives upgrade and reinstall | Full | Same | I (same version reinstalled) |
| Concurrent changes not lost | Full | Compare-and-set with retry | I, U |
| Deleted users and channels handled | Full | Old entries have no effect and can be removed | U |
| Storage failures handled | Full | Members blocked until storage works again | U |
| Export and import | Full | General tab and admin API | I, U; buttons – |

## 10 to 14. Project

| Requirement | Status |
|---|---|
| Dependencies modernized, license and attribution kept | Done |
| No Mattermost core changes | Done |
| Unit and integration tests | Done. See [test/README.md](test/README.md) |
| Package installable by upload | Done. Tested through the upload API on 11.7.0 |
| Tests in the target Docker deployment, and on desktop and mobile apps | **Not done** |
| Security and compatibility reports, guides, README, changelog | Done |
