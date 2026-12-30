# Installation

## Before you start

- **If the old Disable DM plugin (`disable-dm`) is installed, remove it.** It blocks every direct
  message, including those this plugin allows.
- By default, direct messages between regular members are blocked as soon as the plugin is enabled. To
  prepare first, choose a quiet moment, enable the plugin and then authorize members.
- Read the [known gaps](SECURITY_REPORT.md#known-gaps).

## Install

1. Allow plugin uploads. This cannot be changed in the System Console. In `docker-compose.yml`, add to
   the Mattermost service:

   ```yaml
   environment:
     MM_PLUGINSETTINGS_ENABLEUPLOADS: "true"
   ```

   Apply it with `docker compose up -d`. Mattermost restarts.
2. Go to **System Console > Plugins > Plugin Management**.
3. Under **Upload Plugin**, choose `com.bitit.member-permissions-1.0.0.tar.gz` and select **Upload**.
4. Find **BITIT Member Permissions** in the list and select **Enable**.
5. Open **System Console > Plugins > BITIT Member Permissions**. If the page is empty, reload the browser.

To check it, sign in as a regular member and open a direct message with another regular member. A
notice should replace the message box.

After installing, consider turning uploads off again. Anyone with System Admin access can otherwise
install code on the server.

Uploaded plugins must survive container updates, so `/mattermost/plugins` and
`/mattermost/client/plugins` should be volumes. The official Compose file already does this. The
configuration is in the database.

Then follow the [administrator guide](ADMIN_GUIDE.md) to configure users and channels.

## Upgrade

1. Export the configuration from the **General** tab.
2. Upload the new package the same way and confirm that it replaces the old one.

Rules are not enforced for the moment the plugin takes to restart. The configuration is kept, even if
the plugin is removed and installed again.

## Back up

**General > Export** downloads a JSON file with the settings, permissions and channel modes. Restore it
with **Choose file to import**. It refers to users and channels by ID, so it only suits the same server.

The export does not include the audit log. A PostgreSQL backup includes everything.

## Roll back

- **To suspend the rules,** clear **Enforce permissions** on the General tab. Nothing is lost.
- **To return to an earlier version,** upload its package over the current one. If the page
  then shows an error and only the Backup section, import a backup made with that version.
- **To remove the plugin,** use Plugin Management.

**When the plugin is disabled or removed, everyone can send direct messages and post again.**

## Build from source

Install Go 1.26.12 or later, Node.js 24 and Make, then run `make dist`. The package is written to `dist/`. Run
`make test` for unit tests; [test/README.md](../test/README.md) covers integration tests.
