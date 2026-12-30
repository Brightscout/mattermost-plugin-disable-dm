# Integration tests

These tests install the package on a real Mattermost server and act as real users through its REST
API. They create users, teams and channels and replace the plugin's configuration.

**Never point them at a production server.** Use an empty, disposable Mattermost 11.7.0 Team Edition.
The tests create its first account, which becomes the System Admin.

The server needs these settings:

```
MM_PLUGINSETTINGS_ENABLEUPLOADS=true
MM_TEAMSETTINGS_ENABLEOPENSERVER=true
MM_SERVICESETTINGS_ENABLEUSERACCESSTOKENS=true
MM_SERVICESETTINGS_ENABLEBOTACCOUNTCREATION=true
MM_RATELIMITSETTINGS_ENABLE=false
```

Then run:

```
MM_TEST_URL=http://127.0.0.1:18065 make integration-test
```

Each run creates about 45 users and does not remove them. Team Edition stops creating users at its
limit, so start with a new database after four runs.
