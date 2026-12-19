# Discord application architecture

SCOIFA installs two Discord applications with separate bot credentials and purposes. Shaky handles member requests continuously. Whacky changes the server layout when a guild operator explicitly applies a reviewed plan.

```mermaid
flowchart LR
  Member[Members and event organizers] -->|Slash commands| Discord[Discord guild]
  subgraph Node["node-01 · NixOS ARM64"]
    Shaky["Shaky Bot · scoifa-bot · systemd"]
    DB[("Private SQLite database")]
    Shaky <-->|Events, teams, ratings and reminder state| DB
  end
  Discord <-->|Gateway and REST| Shaky
  Shaky -->|Public discovery, optional| GitHub[GitHub public API]
  subgraph Operator["Authorized operator workstation"]
    Layout[Reviewed YAML] --> Whacky["Whacky Bot · guildctl"]
    Whacky <--> State[("Private resource bindings")]
  end
  Whacky -->|REST with explicit apply approval| Discord
```

Shaky opens an outbound Discord Gateway connection with the Guilds intent and responds over REST. The NixOS unit passes the runtime token via a systemd credential. SQLite holds event registrations, team scores, feedback and opt-in reminder state for one guild. GitHub and the reviewed directory are optional discovery sources. The [command guide](community.md) describes member data and permissions.

Whacky uses Discord REST calls and stores logical-key bindings on the operator side. It opens no Gateway session, so Discord can show Whacky offline while requests succeed. Keep its credentials away from the runtime service. Server management permissions belong to Whacky, while Manage Events belongs to the humans authorized to run Shaky’s organizer commands.

See the [provisioning runbook](provisioning.md) and [deployment runbook](deployment.md) for the two operator workflows.
