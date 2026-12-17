# audit Integration Service

## Purpose

Compliance module that integrates with the local regulator. After the front cashier reads an ID and completes verification, this service receives the result and reports internet-access records. The regulator platform itself cannot be replaced with an in-house implementation.

## Tech

Uses the identity-audit system designated by the local public security / culture and tourism authorities; the Go service calls its API to submit reports; verification results and log copies are kept in MySQL `audit_logs`.

## Responsibilities

- Receives ID verification results from the cashier and decides allow / block.
- Identity registration verification, internet-access record reporting, and terminal identity binding.
- Minor-protection rules, blacklist, and abnormal-behavior alerts.
- Retention and querying of audit logs for regulatory inspections.

## Conventions

- This service only handles integration and log retention; the regulator platform software is not developed in this project.
- The central dashboard only takes archived copies; regulatory reporting is done at the store level.
- ID reading happens at the cashier; this service does not drive the card reader.
- The concrete API is determined by the requirements of the local authority.

## Implemented

`go.mod` (module `netbar-audit`) + `cmd/auditd/main.go` + `internal/store/`. Listens on `:9107` by default; data goes to SQLite (`-db data/auditd.db`, transitional), pass `-dsn` to switch to MySQL. Tables: `audit_logs` (ID numbers stored masked), `report_queue` (queue of entries awaiting report to the regulator).

Endpoints: `GET /health`, `GET /api/status` (real-name requirement and reporting status), `POST /api/identity` (receives ID verification results), `GET /api/logs?machine_id=` (audit logs), `GET /api/reports/pending` (pending report queue), `GET /api/reports/stats` (counts by status), `POST /api/reports/flush` (manually trigger one reporting pass).

**Reporting worker**: every 30 seconds (`-report-interval`) the background worker consumes `report_queue`. When `-report-target` points to an HTTP address it integrates with the regulator system; when it points to a local path it writes a JSONL file (demo). Failures are retried automatically; beyond 3 attempts (`maxAttempts`) an entry is marked failed and no longer retried. The production version must integrate with the system designated by the local public security / culture and tourism authorities; the demo logic must not be used as a substitute.

## TODO

- [ ] Confirm the system and API spec designated by the local public security / culture and tourism authorities
- [x] Receive ID verification results (POST /api/identity; number masked before storage and queued for reporting)
- [ ] Validate verification result format and block blacklisted entries
- [x] Reporting worker (periodic queue consumption + 3 retries + status stats, dual HTTP / file targets)
- [ ] Integrate with the real regulator API (signature, encryption, retransmission policy)
- [x] `audit_logs` table and `report_queue` (GET /api/logs, GET /api/reports/pending)
- [ ] Automatic retention cleanup and archiving
- [ ] Reporting reconciliation (receipt checks, failure alerts)
- [ ] Dead-letter view for the report queue (failed entry queries)
- [ ] Minor-protection and blacklist rules
- [ ] Abnormal-behavior alerts
- [ ] Periodic export and support for regulatory inspections
