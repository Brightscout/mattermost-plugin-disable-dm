# BITIT Member Permissions

A Mattermost plugin that controls who can send direct messages and who can post in each channel.
It works on Mattermost Team Edition 11.7.0 without a paid license.

- **Direct messages:** members can only message System Admins and members you have authorized.
- **Group messages:** blocked when they would let two restricted members talk privately.
- **Channels:** stop individual members from posting, or make a channel read-only.
- **Administration:** a page in the System Console, with bulk changes, an audit log and backups.

Rules are enforced on the server, so they apply to the web, desktop and mobile apps, the REST API,
bots and webhooks. Read the [known gaps](docs/SECURITY_REPORT.md#known-gaps) before relying on them.

## Documentation

- [Installation, upgrade, backup and rollback](docs/INSTALL.md)
- [Administrator guide](docs/ADMIN_GUIDE.md)
- [Security report](docs/SECURITY_REPORT.md)
- [Compatibility report](docs/COMPATIBILITY.md)
- [Requirements matrix](REQUIREMENTS_MATRIX.md) and [implementation plan](IMPLEMENTATION_PLAN.md)

## Development

You need Go 1.26.12 or later, Node.js 24 and Make.

```
make dist    # Build dist/com.bitit.member-permissions-1.0.0.tar.gz
make test    # Unit tests
make check   # Formatting, go vet and type checks
```

[test/README.md](test/README.md) explains how to run the integration tests.

| Path | Contents |
|---|---|
| `server/plugin.go`, `server/api.go` | Mattermost hooks and the REST API |
| `server/permissions` | Permission decisions |
| `server/policy` | The stored policy and how it may change |
| `server/store` | Storage, caching and the audit log |
| `webapp/src` | Member interface; `webapp/src/admin` is the System Console page |

## License

MIT. Based on [mattermost-plugin-disable-dm](https://github.com/Brightscout/mattermost-plugin-disable-dm)
by [Brightscout](https://www.brightscout.com). See [LICENSE](LICENSE).
