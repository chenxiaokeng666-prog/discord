# Operate the SCOIFA Discord applications

## Deployment record

The first deployment ran on node-01, a Raspberry Pi 4 with 4 GB RAM, a 256 GB USB SSD and ARM64 NixOS. The node used Wi-Fi for connectivity, a pinned private NixOS deployment flake and private ZeroTier administration. systemd ran Shaky with SQLite persistence. Operators previously registered guild slash commands and ran the community bot. A reviewed Whacky apply also completed with an empty follow-up diff.

These are prior operator observations. To establish current health, use the approved private management path, check the service and logs, and exercise a read-only slash command in the intended guild. Keep private deployment configuration and evidence in the operator workspace. [Node commissioning record](https://github.com/scoifa/infra/blob/main/docs/node-01.md)

## Install applications and tools

1. Create separate **Shaky Bot** and **Whacky Bot** applications in the Discord Developer Portal. Use Guild Install in a guild you are authorized to administer.
2. Install Shaky with `bot` and `applications.commands`. Give it access only where members will use commands and enough permission to respond. Its gateway requests the Guilds intent without privileged intents. Select trusted event organizers in Discord and give those people Manage Events. Keep role, channel and guild administration out of Shaky’s permissions.
3. Install Whacky with `bot` for provisioning REST calls. Grant the scoped permissions and role placement described in the [provisioning guide](provisioning.md#whacky-bot-guild-provisioning). Use a separate Provision token only on the operator workstation.
4. Build both tools from an approved revision with `nix build`. The executables are under `result/bin/`. Linux AMD64 and ARM64 packages are available from the flake.

The Guild Install authorization and the join invitation for student members are separate. Keep bot tokens inside an approved password or secret manager. [Discord application installation](https://docs.discord.com/developers/quick-start/getting-started)

## Configure and register Shaky

In the private NixOS deployment flake, add `inputs.discord.url = "github:scoifa/discord";`, lock a reviewed revision, and include `inputs.discord.nixosModules.default` in the node modules. The following values are examples.

```nix
services.scoifa-bot = {
  enable = true;
  guild = "123456789012345678";
  tokenFile = "/run/secrets/scoifa-discord-runtime";
  timezone = "Asia/Kolkata";
  githubOrg = "scoifa";
  communityFile = "/etc/scoifa/community.yaml";
};
```

`githubOrg` and `communityFile` are optional. The latter uses the [reviewed directory schema](../examples/community.yaml). Provision the token file through the host secret manager, readable by systemd. Keep its contents out of the Nix store. In particular, avoid importing the token as a Nix path, using `builtins.readFile`, or placing it in a unit environment declaration as a literal. The module’s `LoadCredential` copies the secret into the service's private credential directory and passes the credential path through `SCOIFA_BOT_TOKEN_FILE`. The unit uses `DynamicUser` and the persistent state path `/var/lib/scoifa-bot/community.db`. [systemd credential and state-directory reference](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html)

Register commands explicitly with the same feature options used by the service. Paths and the guild below are supplied by the authorized operator. Registration updates commands for that app in the selected guild and exits without opening the runtime database. The service itself does not register commands on start.

```sh
SCOIFA_BOT_TOKEN_FILE="$runtime_token_file" ./result/bin/scoifa-bot \
  --guild "$guild" --github-org scoifa --community "$directory" --register-commands
```

Omit both optional flags when their sources are unused. After dropping a feature, review the app’s existing guild commands, since registration upserts advertised commands and leaves old ones in the guild. Remove stale commands separately through an approved Discord operation.

## Start, inspect and update

Use these commands only on the authorized node. Coordinate deployment through the [infrastructure activation guide](https://github.com/scoifa/infra/blob/main/docs/operations.md). On first activation the unit starts with the system if enabled.

```sh
systemctl status scoifa-bot.service --no-pager
journalctl -u scoifa-bot.service -b -n 50 --no-pager
sudo systemctl start scoifa-bot.service
sudo systemctl restart scoifa-bot.service
```

Status and logs are diagnostic reads. Start and restart are changes that require operator approval. After an authorized change, confirm the unit stays active, check logs privately, and run `/event upcoming` from a normal member account in the selected guild. Share only redacted observations.

For an update, record the running node generation, current Discord revision and rollback point. Take a database backup and retain the previous private flake lock. From the private deployment checkout, run `nix flake update discord`, or update the input to an explicitly reviewed commit, and review the lock diff. Build the node generation with `nixos-rebuild build --flake .#node-01`. Review the closure and smoke-test the new binaries with synthetic data. Test and switch the generation only through the approved activation procedure. If slash command definitions changed, re-register with the matching binary and feature options. Verify command access and the database after activation.

## Rotate credentials or replace an application

- **Rotate a token for the same application.** Coordinate the reset in the Discord Developer Portal. Update the approved secret store, then restart Shaky to reload its systemd credential. Verify access and service health. For Whacky, replace its workstation secret and verify a read-only plan. Existing role/channel bindings remain associated with the guild. Never log or paste the old or new token.
- **Replace Shaky.** Install the replacement app in the same guild with the reviewed scopes and permissions. Register its commands and stop the old runtime before starting the replacement against the same database and guild ID. Validate events, optional discovery and an ordinary member’s access. Remove the old app once the new one is verified and the guild owner approves. Two apps installed temporarily can expose duplicate command names.
- **Replace Whacky.** Install the replacement app and confirm role height, Manage Channels, Manage Roles and private channel visibility. Assign the intended Organizers access before provisioning. Reuse the existing guild-specific bindings and make a read-only plan. Treat every proposed create as a review item.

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

Back up SQLite using its online backup command, which takes a consistent snapshot while the service runs. Make a new backup in a private, operator-readable directory. Use a destination without quote characters and verify the snapshot.

```sh
umask 077
sqlite3 "$database" ".backup '$backup'"
sqlite3 "$backup" 'PRAGMA integrity_check;'
```

Expect `ok`. Use authorized access to the unit state directory, including when it is backed by `/var/lib/private`. Encrypt backup copies and expire them according to the agreed retention period. Separately back up Whacky’s private state and the precise private layout revision. Keep all these files outside Git.

To restore, stop the unit and confirm it is stopped. Verify the backup again. Move the current database and any `-wal`, `-shm` or rollback journal alongside it into a separate private recovery directory. Restore the verified backup at the service’s configured path, keeping the state directory and database ownership and restrictive modes consistent with the existing systemd-managed state. Do not guess a fixed DynamicUser UID. Start the unit with the same guild and check a known event or registration. Reapply privacy deletions that occurred after the snapshot before reopening access. A restored snapshot can also make previously attempted reminders eligible again.

## Roll back

If an approved update fails, stop Shaky and keep the failed database and logs privately for diagnosis. Restore the previous node generation or lock revision via the infrastructure runbook. If a database migration is incompatible with the older binary, restore the verified pre-upgrade database after reviewing post-backup changes and privacy requests. Re-register the prior slash command definitions if required and review any commands left behind by the newer version. Confirm the unit, a member read-only command and known data before closing the recovery. An old Nix generation does not restore SQLite, Discord server changes or reset tokens.

## Troubleshoot

| Symptom | First checks |
| --- | --- |
| Private administration unavailable | Use the approved ZeroTier access procedure and console recovery. Check Wi-Fi and private reachability on the node. |
| Unit fails on startup | Inspect the journal privately. Check token-file existence and secret-manager ordering, outbound DNS/TLS, guild selection, database access, and whether the selected build supports the database schema. |
| Slash commands absent | Verify Guild Install scopes, application and guild selection, command registration, optional feature flags and member/channel access. |
| Reminder missing | Verify confirmed registration, opt-in, the start time and Discord DM settings. Delivery is a single attempt after a durable claim. |
| Whacky offline, missing channel or pending create | REST works independently of presence. Use the [private staff and ambiguous creation procedures](provisioning.md#staff-visibility-incident). |
| A new build has the wrong behavior | Verify the lock revision and unit executable. Revisit the approved activation, migration and rollback record. |

## Disposable guild rehearsal

1. Confirm permission to change the guild and register commands. Use distinct provisioning and runtime applications.
2. Validate the example. Review the plan, apply its digest, and verify that a subsequent diff is empty. Verify visibility and announcements using an ordinary student account. Add an unmanaged channel of a conflicting name and check that the plan stops.
3. Create a one-seat workshop. Register with two test accounts, withdraw the first, and confirm the second can see their promoted status. Opt into a reminder with one account and verify the other receives none. Exercise cancellation and privacy deletion.
4. Restore a backup using synthetic data. Record the program version, guild features, effective permissions and outcomes. Keep credentials and personal Discord IDs out of public issues.

The public GitHub commands read API data on request. A guild operator can use a dedicated Discord GitHub webhook for an approved updates channel and configure repository-side pull-request and release deliveries. Limit the webhook to approved public repositories and keep its URL in the corresponding GitHub settings. The runtime has no inbound webhook listener.
