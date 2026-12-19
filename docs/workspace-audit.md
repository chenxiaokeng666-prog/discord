# SCOIFA workspace handoff

Audited 2026-12-19 on the founder's NixOS workstation. The mounted Windows workspace contains seven repositories and two additional linked infrastructure worktrees. The authenticated GitHub organization inventory matched the seven repositories. GitHub returned 24 open issues and zero open pull requests across the organization. A repository lookup and organization search found no existing Discord bot or tracked Discord work.

| Checkout | Work found | Existing ownership |
| --- | --- | --- |
| `.github` | `scoifa-platform-repository-map` matched the remote branch. Local documentation differences normalized away when ignoring CRLF. | Governance, student pilots, roadmap and decisions |
| `infra` | `scoifa-platform-pi-readiness` matched its remote branch. Most apparent edits were CRLF, with two remaining executable-mode differences. Some linked worktrees still use Windows absolute paths. Local tracking refs are older than GitHub. | NixOS host policy, provisioning and K3s installation |
| `website` | Clean `scoifa-website-backlog` matched its remote branch. | Public site, publishing guide and browser-based student project builder |
| `workshops` | Clean `scoifa-node-kit-operator-workshop` matched its remote branch. | Hands-on workshop material |
| `services` | `scoifa-hosting-artifacts` matched its remote branch. Local status-service differences normalized away when ignoring CRLF. | Go status workload and student publishing experiments |
| `cluster` | Clean `scoifa-cluster-ci-reader` matched its remote branch. The checkout lacked a local `origin/main` ref. | Kubernetes workloads, policies and disposable K3s rehearsal |
| `scoifactl` | Clean `scoifactl-service-inspection` matched its remote branch. | Standalone Go CLI and pinned Nix packaging |

The two mounted linked worktrees could be inspected using their explicit Git metadata and worktree paths. Their branch tips also matched GitHub. The remote SHA checks covered the active branches and linked worktrees. Local-only branch names and stale tracking refs remain, so comparisons against cached `origin/main` alone do not establish whether an arbitrary commit was published. No existing refs, working trees, hooks or checkout settings were changed during the audit.

The GitHub backlog includes Pi storage, activation and rollback evidence, ARM64 K3s rehearsal, and student publishing usability. The community roadmap connects physical infrastructure to specific student needs. The Discord bot can run independently and follows the standalone Go and Nix approach used by scoifactl. It has no dependency on the lab status workload or access to Kubernetes.

The private image flake and its image-result link were present. At audit time the saved wired profile was inactive, the Ethernet device reported unavailable, and routing to the expected management address would have used Wi-Fi. Initial SSH commissioning is founder-provided evidence. Current connectivity, configuration transfer, monitoring, K3s activation and rollback still need read-only verification on the intended private link. Existing [infrastructure issues](https://github.com/scoifa/infra/issues) already track the commissioning work.

The existing [Codex tooling notes](https://github.com/scoifa/.github/blob/HEAD/docs/codex.md) record prior Windows revisions of Ponytail, Elephant–Goldfish and heydamir Unslop. No matching active packages were found in the NixOS skill and plugin locations checked. The community repository has its own hook configuration. Agent Reach was recorded as optional, and no installation was needed for this audit.
