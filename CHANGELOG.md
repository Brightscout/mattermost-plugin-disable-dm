# Changelog

## 1.0.0

First release as BITIT Member Permissions, based on Brightscout's Disable DM 1.0.0.

### Added

- Direct and group message rules based on System Admins, authorized members and regular members
- Restricted members and read-only modes for public and private channels
- System Console page with user, channel and audit log tabs, bulk changes, export and import
- Read-only notices in the web and desktop apps
- Unit tests, and integration tests against a real server

### Changed

- The plugin ID is now `com.bitit.member-permissions`. Mattermost treats it as a new plugin, so remove
  `disable-dm` when you install this one.
- Requires Mattermost 11.7.0 or later. Built with Go modules, for Linux AMD64 only.
- CI builds and tests the package but no longer publishes releases.

### Removed

- The settings Reject DMs, Reject Group Chats and Rejection Message
