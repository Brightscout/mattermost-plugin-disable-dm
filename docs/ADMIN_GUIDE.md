# Administrator guide

Open **System Console > Plugins > BITIT Member Permissions**. Only System Admins can use this page.
Changes apply immediately, to the next message anyone sends. The Save button at the bottom is not needed.

## Direct messages

| From / to | System Admin | Authorized member | Regular member |
|---|---|---|---|
| **System Admin** | Yes | Yes | Yes |
| **Authorized member** | Yes | Yes | Yes |
| **Regular member** | Yes | Yes | **No** |

To authorize someone, open **Users**, search for them and select **Allow Member Direct Messages**. For
several people, select their rows and use **Allow direct messages**.

Good to know:

- Members can still open a conversation with anyone, but cannot send anything in it. Existing
  conversations stay readable.
- Removing the permission also stops replies in that member's existing conversations.
- **Group messages** are blocked when two or more participants are regular members. This applies to
  authorized members too. Only System Admins can always post in them.
- **Guests** count as regular members.
- **Bots** belonging to a plugin, a System Admin or an authorized member can message anyone. A bot owned by
  a regular member follows that member's rules. You can also authorize a bot itself.

## Channels

Each channel has a posting mode, set on the **Channels** tab:

| Mode | Who can post |
|---|---|
| **Normal** | Everyone Mattermost allows |
| **Restricted members** | Everyone except the members you restrict |
| **Read-only** | System Admins and the members you authorize |

To restrict or authorize people, select **Members** next to a channel, select people and use
**Restrict** or **Authorize**. Remove someone from a list with the × beside their name.

Members who cannot post can still read, search, download files, react and get notifications. They cannot
post, reply, edit, pin, upload files, or change the channel's name, header or purpose. They can still
delete their own messages, if Mattermost allows it.

Good to know:

- Restricting someone in a Normal channel switches it to Restricted members.
- Changing the mode keeps both lists, but only the one for the current mode is used.
- A member is only ever on one of the two lists. Adding them to one removes them from the other.
- **Restore defaults** sets Normal mode and clears both lists.
- New members of a read-only channel cannot post until you authorize them.
- Authorizing someone does not add them to the channel.
- **Bots** need authorization to post in a read-only channel, even if a System Admin owns them.
- **Webhooks** follow the rules of the member who created them.
- Channel Admins and Team Admins have no exemption. Authorize them if they should post.

## Audit log

Shows who changed which permission, when, and the values before and after. Message content is never
recorded. The latest 10,000 or so entries are kept. Turning the log off is recorded too.

## Solving problems

**A member sees "Your permissions could not be verified".** The plugin could not read its data, so it
blocks members until it can. Check **System Console > Server Logs** for `com.bitit.member-permissions`.

**The page shows an error and only the Backup section.** The stored configuration cannot be read. If the
server log says it is unusable, import a backup there.

**Someone can post when they should not.** Check that the plugin is running in Plugin Management, that
**Enforce permissions** is on, and that they are not a System Admin.
