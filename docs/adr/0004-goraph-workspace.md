# 0004. The template is a goraph workspace

Status: accepted

- **Context:** [goraph](https://github.com/tung-dnt/goraph) compiles an approved feature graph (`specs/**.yaml`) into Go and judges
  the architecture of the repository. This template used to be graph-ready but not a workspace, and `goraph init` patched its justfile
  and CI. The checks that lint, race, vulnerability and secret scans do belong to Go tooling, not to goraph
  ([goraph ADR 0016](https://github.com/tung-dnt/goraph/blob/main/docs/adr/0016-goraph-template-and-go-tooling-checks.md)).
- **Decision:**
  - The template carries `goraph.yaml`, `.goraph/` and goraph as a Go tool in `go.mod`. `goraph init <module> <dir>` clones it,
    renames the module and the app word `goraphtemplate`, records the template commit, and pins goraph.
  - `architecture.domains: [note]` makes the hand-written `note` domain judged by the goraph-native layout, as a generated domain is.
    `cmd/**` and `pkg/**` are excluded from that check.
  - `just graph` (`goraph validate`, `generate --check`, `report`) is part of `just check` and of CI. Lint, race tests, govulncheck,
    gitleaks and osv-scanner are the template's own recipes.
  - `just lint` builds `golangci-lint` with goraph's plugin (`.custom-gcl.yml`), which enforces ARC-021 (no `init`, no
    `//go:linkname`) and CON-008 (no package-level `var`) in `commands` and `queries`.
  - [AGENTS.md](../../AGENTS.md) and the `goraph` skill (`.omp/skills/goraph`) hold the loop: spec, approve, validate, generate,
    implement leaves, verify.
- **Why:** A workspace keeps one set of architecture rules, goraph's, in a repository that builds, tests and lints with no goraph
  installed beyond the pinned tool.
- **Limits:** goraph generates actions, leaves, workflows and the architecture policy; HTTP adapters, SQL and the server wiring are
  hand-written, with oapi-codegen and sqlc generating their own files. A workspace is only as current as the versions the template
  pins: goraph, the lint plugin tag and golangci-lint.
- **Revisit if:** goraph generates the HTTP adapter, or the plugin changes its settings.
