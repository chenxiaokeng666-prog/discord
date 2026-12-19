# Deploy the SCOIFA Discord bot

Run one bot process with one private SQLite database per guild. The runtime opens only outbound connections to Discord and optionally GitHub. Keep administrator and provisioning credentials out of the runtime host.

## NixOS

Import `discord-bot.nixosModules.default` from the pinned flake input, then enable the service in a deployment configuration.

```nix
services.scoifa-bot = {
  enable = true;
  guild = "123456789012345678";
  tokenFile = "/run/secrets/scoifa-discord-runtime";
  githubOrg = "scoifa";
  communityFile = "/etc/scoifa/community.yaml";
};
```

Place the token file through your secret manager outside the Nix store. The service manager passes it as a credential. The module stores SQLite data under the service's private state directory and does not register Discord commands on startup. Guild operators register commands using the same options on an approved workstation.

## Docker

Build the pinned archive on the architecture that will run it.

```sh
nix build .#dockerImage
docker load < result
```

Use a private host directory writable by UID 65532 and a token file readable by that UID. Substitute approved absolute host paths below. The container opens no listening ports.

```sh
docker run --rm --name scoifa-bot \
  --mount "type=bind,src=$data,dst=/data" \
  --mount "type=bind,src=$token_file,dst=/run/discord-token,readonly" \
  --env SCOIFA_BOT_TOKEN_FILE=/run/discord-token \
  scoifa-discord-bot:0.1.0 --guild "$guild" --github-org scoifa --database /data/community.db
```

## Backup and restore

Back up the runtime database with the SQLite shell's online backup command. Use a new file in a private backup directory.

```sh
umask 077
sqlite3 "$database" ".backup '$backup'"
sqlite3 "$backup" 'PRAGMA integrity_check;'
```

Expect `ok` from the check. Keep encrypted copies according to the group's agreed retention period. Provisioning state is separate. Back it up after an apply together with the exact configuration revision. Keep exports private if they include restricted channel names or topics.

To restore, stop the bot, verify the backup again and preserve the stopped database and any journal files in a separate private directory. Install the backup at the configured database path with the service's ownership and restrictive permissions, then start the bot in the same guild. Verify a known event and registration. A backup predating a privacy deletion may contain the old data. Repeat any known deletions after restoring it before opening access. Expire affected backups on the normal retention schedule. A restored snapshot can also make previously delivered reminders eligible again if their attempt was made after the backup. Rehearse with synthetic data and a disposable guild before relying on a production restore.

## Disposable guild rehearsal

1. Confirm permission to change the guild and register commands. Use distinct provisioning and runtime applications.
2. Validate the example. Review the plan, apply its digest, and verify that a subsequent diff is empty. Verify visibility and announcements using an ordinary student account. Add an unmanaged channel of a conflicting name and check that the plan stops.
3. Create a one-seat workshop. Register with two test accounts, withdraw the first, and confirm the second can see their promoted status. Opt into a reminder with one account and verify the other receives none. Exercise cancellation and privacy deletion.
4. Restore a backup using synthetic data. Record the program version, guild features, effective permissions and outcomes. Keep credentials and personal Discord IDs out of public issues.

The public GitHub commands read API data on request. A guild operator can use a dedicated Discord GitHub webhook for an approved updates channel and configure repository-side pull-request and release deliveries. Limit the webhook to approved public repositories and keep its URL in the corresponding GitHub settings. The runtime has no inbound webhook listener.
