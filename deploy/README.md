# Deployment

Deployment topology (four tiers):

| Tier | Directory | Role |
|------|-----------|------|
| IDC | `IDC/` | Multi-store center: resource hub, licensing, reporting, remote ops |
| Server | `3zy-server/` | Per-store hub (`portal`) plus 9 backend services + C++ diskless |
| Client | `3zy-client/` | Customer machines: guardian daemon, UI, patcher |
| Cashier | `3zy-cashier/` | Front desk: account opening, top-up, ID verification |

Each program ships as a single binary with a sibling JSON config file. Build outputs land in
`*/output/` (git-ignored). To assemble a deployment, copy the corresponding `output/` directory
to the target machine and edit the JSON configs.

- Start order and config reference: `docs/RUNNING.md`
- End-to-end smoke test: `scripts/e2e.sh`
- Local startup: `scripts/start.sh`

Runtime data (`*.db`, `data/`, `cache/`, `*.log`) is intentionally excluded from git.
