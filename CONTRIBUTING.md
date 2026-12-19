# Contribute to SCOIFA Discord

Use Go 1.26 or enter the pinned shell with `nix develop`. The CLI entry points are in `cmd/`. `internal/provision` implements YAML validation, REST calls and reconciliation, `internal/bot` defines slash commands, `internal/events` owns SQLite, and the discovery readers are in `internal/directory` and `internal/githubfeed`.

```sh
go vet ./...
go test -race ./...
go run ./cmd/guildctl validate --config examples/student-community.yaml
nix fmt
nix flake check --all-systems --no-build --no-update-lock-file
nix build --no-update-lock-file
```

Use synthetic guild data, a temporary state directory and mock APIs for tests. Review diffs for credentials, guild exports, private IDs and databases before committing. Add migrations in order and test upgrades with a previous-version fixture. For any Discord API change, record the observed behavior and permissions in an authorized disposable guild. See the [open issues](https://github.com/scoifa/discord/issues) and [organization contribution guide](https://github.com/scoifa/.github/blob/main/CONTRIBUTING.md).
