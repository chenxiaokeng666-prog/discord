# SCOIFA Discord Bot

Community software for student computing groups. The repository has two independent entry points. `guildctl` reviews and applies Discord server configuration. `scoifa-bot` runs community commands with its own app and credentials.

## Review a guild configuration

Use Go 1.26 on Linux. The example includes a category, read-only text announcements, a voice channel and private planning. Validate it without network access.

```sh
go run ./cmd/guildctl validate --config examples/guild.yaml
```

Create a dedicated Discord application and bot for provisioning. Put its role above the roles it will manage and grant Manage Channels, Manage Roles and visibility of the channels being managed. For the sample private channel, create the Organizers role first, give it to the provisioning bot, and put the role's ID and the guild ID in the configuration. Keep the bot's own management role above Organizers. Review effective permissions in Discord, especially if other roles grant overrides.

Load the bot token from a private environment as `SCOIFA_PROVISION_TOKEN`. Select the guild and use the same private state file for every command.

```sh
guildctl plan  --config guild.yaml --guild "$guild" --state "$state"
guildctl diff  --config guild.yaml --guild "$guild" --state "$state"
guildctl apply --config guild.yaml --guild "$guild" --state "$state" --approve "$reviewed_digest"
guildctl diff  --config guild.yaml --guild "$guild" --state "$state"
```

The plan contains before and desired values and an approval digest. Apply independently re-reads Discord and rejects a stale digest. The final diff should be empty. Run provisioning first in a disposable guild. A successful apply records stable logical keys to Discord IDs. Removing a key from YAML leaves its resource untouched. Keep its binding if you plan to manage that resource again. Role colors and permissions in YAML are integers. Channel topics can be cleared with an empty string. Optional positions use Discord's sibling positions and may move neighboring channels.

An existing name that would collide with a create stops the plan. Set a verified resource ID and include the guild ID in YAML to take ownership. Export can produce a starting point:

```sh
guildctl export --guild "$guild" > guild-export.yaml
```

Export covers visible categories, text, announcement and voice channels, and unmanaged roles. Member overwrites and overwrites on integration roles stay in Discord. Review the export before sharing or adopting it. Private channels excluded by the bot's visibility are absent from exports. Existing overwrite entries outside the declared roles are preserved. Settings on each declared overwrite are authoritative. Native announcement channels require Community to be enabled. Read-only announcements on regular text channels use role overwrites.

Run one provisioning operator per guild and keep the local state in a private, persistent directory. If a create response is lost, the pending entry stops automatic retries. Inspect Discord and its audit log, then supply the verified resource ID in a guild-bound config and review a fresh plan. If you establish that Discord never created the resource, back up the state and remove only that pending binding with provisioning stopped.

See the [workspace audit](docs/workspace-audit.md) for the NixOS handoff. Reconciliation is tested with simulated Discord state. A live guild rehearsal requires explicit authorization.
