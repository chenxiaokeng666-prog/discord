# Whacky Bot guild provisioning

Whacky is the on-demand Discord application used by `guildctl`. It uses REST without a Gateway session and can appear offline during a successful apply. An authorized operator installs it with the `bot` scope. Grant View Channel, Manage Channels and Manage Roles where needed, and keep its highest role above the roles it manages. Grant Manage Server only for native Community onboarding. Test with ordinary member and organizer accounts. Administrator is unnecessary for the example layout.

## Schema

Use one YAML document with `version: 1`. Unknown fields, conflicting IDs and invalid references fail validation.

| Field | Meaning |
| --- | --- |
| `guild` | Optional guild ID. Required in the YAML when any explicit resource `id` is used. Live commands always require `--guild`. |
| `roles[]` | Stable `key`, display `name`, RGB integer `color` (`0xRRGGBB` allowed), optional Discord permission bitset `permissions` (default 0) and optional `id`. |
| `channels[]` | Stable `key`, `name`, `type` (`category`, `text`, `voice`, `announcement` or `forum`), optional category key `parent`, `position`, `topic` and `id`. Topics apply to text, announcement and forum channels. An empty topic clears it. |
| `channels[].overwrites[]` | Logical `role` key or the reserved `everyone` key for Discord’s @everyone. `allow` and `deny` are non-overlapping integer permission bitsets. Unspecified overwrite entries stay in Discord. |
| `onboarding.default_channels` | Optional list of seven or more managed channel keys. Used only when intending to manage native Community defaults. |

Keys start with a lowercase letter and contain lowercase letters, digits and hyphens. Keep keys stable when renaming something. Assign explicit positions from 0 to 499. Positions must be unique within each parent and channel group. Text, announcement and forum share a group. A category has no parent. Declare positions for existing and new channels you want ordered. YAML list order alone leaves existing positions in place. Review Discord’s resulting order and verify convergence since reordering may shift other channels.

## Inspect, adopt and apply

Use a private directory, keep the same state path on every invocation, and assign one operator per guild. Source the authorized bot token as `SCOIFA_PROVISION_TOKEN` from a private secret store. Shell variables below refer to private paths and authorized guild selection.

```sh
guildctl validate --config "$layout"
guildctl export --guild "$guild" > "$private_dir/guild-export.yaml"
guildctl plan --guild "$guild" --config "$layout" --state "$state"
guildctl diff --guild "$guild" --config "$layout" --state "$state"
guildctl apply --guild "$guild" --config "$layout" --state "$state" --approve "$reviewed_digest"
guildctl diff --guild "$guild" --config "$layout" --state "$state"
```

Export is read-only. It describes visible supported channels and ordinary roles. It omits member and integration-role overwrites and native onboarding settings. Use it privately to identify existing resources. Copy verified IDs into a guild-bound private copy under your desired logical keys. The plan reports binds and any proposed updates. Confirm guild, type, name and parent before adopting. Missing or inaccessible IDs and collisions with visible unmanaged resources stop the plan.

The approval digest covers the configuration, bindings, observed resources and operations. Apply rereads Discord and rejects stale approval. It records bindings and rereads after writes. The final diff should be `[]`. Keep the state outside Git. Removing an entry from YAML leaves the Discord resource and its messages intact. Automatic deletion would risk destroying conversations, role assignments and unmanaged resources after a typo, rename or incomplete export. Retire resources separately with guild-owner approval.

## Staff visibility incident

Whacky created SCOIFA’s private STAFF category, then lost visibility because the bot lacked the Organizers role named in the allow overwrite. Discord’s channel listing can omit channels a bot cannot view. Diagnose an inaccessible bound channel in the Discord UI with a trusted organizer. Check Whacky’s role membership, role hierarchy, effective View Channel permissions and whether child permissions are synced. Recover access before retrying.

For a clean guild, apply [the role-only bootstrap](../examples/staff-bootstrap.yaml) first using the intended final state file, or create and adopt the existing Organizers role explicitly. Assign Organizers to Whacky in Discord and keep Whacky’s management role higher. Then review the full layout. Deny View Channel to `everyone` on STAFF and its children and allow it for organizers. Give Shaky only the access it actually needs. Test that an ordinary member cannot see STAFF and that Whacky still lists it. Extra role or member overwrites can affect effective access in an adopted guild.

## Ambiguous creation incident

A failed channel creation left a pending binding. The client records pending state before the Discord request, because a timeout can occur after Discord has created the resource.

1. Stop concurrent provisioning. Back up the entire private state file and inspect Discord, the guild audit log and effective visibility with an authorized operator.
2. If the resource exists, verify its guild, type, parent and ID. Put that explicit ID on the same logical key in a private guild-bound layout. Keep the pending entry until the approved adoption binds it.
3. If you can establish that creation failed and the resource is absent, remove only the corresponding pending `channel/<key>` or `role/<key>` entry from the state with provisioning stopped. Preserve every other binding. If you cannot establish absence, restore visibility or ask a guild operator to verify it.
4. Generate and review a new plan and digest. Apply only the reviewed plan.
5. Run `diff`, expect `[]`, and verify visibility and ordering in Discord.

Existing SCOIFA channels were adopted in place. Explicitly declaring their positions allowed ordering to be reconciled without deleting the channels.

## Native Community onboarding

Enable Community in Discord before managing native onboarding defaults or creating native announcement or forum channels. Discord’s default mode requires seven default channels and five where @everyone can post. Validate effective permissions after applying the layout. The provisioner manages default channels and preserves prompts. It cannot declare questions, answer options, role assignments or disable onboarding. It refuses to enable a previously disabled configuration that already has prompts. Follow [declarative questions and role selection](https://github.com/scoifa/discord/issues/7) for that limitation. Review those in Discord with the guild owner. Use [starter messages and role guidance](../examples/starter-messages.md) for the manual steps.

References are available in the [Discord guild API](https://docs.discord.com/developers/resources/guild) and [Discord permissions reference](https://docs.discord.com/developers/topics/permissions).
