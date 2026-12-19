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

An existing name that would collide with a create stops the plan. Set a verified resource ID and include the guild ID in YAML to take ownership. Use export to generate a configuration for review.

```sh
guildctl export --guild "$guild" > guild-export.yaml
```

Export covers visible categories, text, announcement and voice channels, and unmanaged roles. Member overwrites and overwrites on integration roles stay in Discord. Review the export before sharing or adopting it. Private channels excluded by the bot's visibility are absent from exports. Existing overwrite entries outside the declared roles are preserved. Settings on each declared overwrite are authoritative. Native announcement channels require Community to be enabled. Read-only announcements on regular text channels use role overwrites.

Run one provisioning operator per guild and keep the local state in a private, persistent directory. If a create response is lost, the pending entry stops automatic retries. Inspect Discord and its audit log, then supply the verified resource ID in a guild-bound config and review a fresh plan. If you establish that Discord never created the resource, back up the state and remove only that pending binding with provisioning stopped.

See the [workspace audit](docs/workspace-audit.md) for the NixOS handoff. Reconciliation is tested with simulated Discord state. A live guild rehearsal requires explicit authorization.

### Native Community onboarding and forums

When Community is enabled, the provisioner can create announcement and forum channels. To manage native onboarding defaults, add `onboarding.default_channels` with logical keys for at least seven default channels. Discord requires at least five channels open for posting to everyone in its default mode. Add Manage Server to the provisioning bot only if managing onboarding. The tool sets the default channels and preserves existing prompts. Review role-selecting prompts through Discord's own permission controls. Discord rejects onboarding defaults that fail its permission checks.

## Run the community bot

Create a second Discord application. Install it in the selected guild with the `bot` and `applications.commands` scopes. The runtime requests no privileged Gateway intents. Give it access to the channels where members will use commands. Event administration checks the invoking member's Manage Events permission.

Build both binaries with `nix build` or `go build -o bin/ ./cmd/...`. Load the runtime token via a private `SCOIFA_BOT_TOKEN_FILE` or `SCOIFA_BOT_TOKEN`. An authorized guild operator explicitly registers commands once and after command changes.

```sh
scoifa-bot --guild "$guild" --github-org scoifa --community examples/community.yaml --register-commands
scoifa-bot --guild "$guild" --github-org scoifa --community examples/community.yaml --database /private/path/community.db
```

- `/event-admin create` schedules a workshop, competition or other event. Enter a start time in the configured timezone (default Asia/Kolkata) or supply an RFC3339 offset. Organizers can cancel upcoming events and view aggregate ratings.
- `/event upcoming` shows upcoming events. Members can join, leave, check a registration, opt into one reminder, and rate a confirmed event after it starts. When a seat opens, the first waitlisted member takes it automatically. Members can check their status in Discord.
- Set `competition:true` when creating a competition, and enter the maximum number of teams as the capacity. A captain can register one team, rename it or withdraw before the start. Other members can browse teams and results with `/competition leaderboard`. Organizers enter or correct scores after the start using `/competition-admin score`. Equal scores share a rank. Coordinate player rosters and scheduling in your Discord forum.
- `/privacy delete confirm:true` deletes a member's registrations, captain-owned teams and scores, reminder preferences and ratings. General Discord message history stays in Discord.
- `/open-source` uses public GitHub data to show repositories, good first issues, pull requests and published releases. It requires `--github-org` and no GitHub token.
- `/discover` searches a reviewed YAML directory for projects, learning and competitions. It requires `--community`. Link recruiting forums, study groups and mentorship resources there. Use `forum` channels, tags and pinned templates for teams to post required skills, open roles, current status or showcase links. Use Discord's polls, scheduled events, announcements and AutoMod where they cover the community workflow.

See [deployment and recovery](docs/deployment.md) for NixOS, Docker, backups and a disposable-guild checklist.
