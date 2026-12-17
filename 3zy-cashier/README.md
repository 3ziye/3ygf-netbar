# 3zy-cashier

## Purpose

A dedicated console for front-desk staff: card issuance, top-ups, checkout, product sales, as well as reading customer ID cards and completing public-security real-name verification.

## Technology

The UI uses Ebitengine (a Go game engine) or Go HTTP + web pages, sharing the same stack as the customer-machine UI; it is deployed on the checkout PC; all requests go through the store server API and never connect directly to MySQL. The ID-card reader is connected via the vendor SDK or as a HID device, and verification results are handled by the store server.

## Responsibilities

- Real-name card issuance: read ID card information, verify it, and bind a machine.
- Session start / end / machine switch / idle session / private-room billing operations.
- Member registration, top-ups, refunds, and points / tier inquiries.
- Product sales, QR-code ordering, payments, and shift-change reconciliation.
- Public-security ID connection: card reading, reporting of face-to-ID comparison results, and blocking on verification failure.

## Conventions

- This machine does not store customer identities or transaction records; all operations write to the database via the server and enter the audit log.
- Offline approval is forbidden when the network is down; operations may be cached and retried, but must not bypass billing or real-name verification.
- ID card information is used only during verification and is never written to local disk.
- It is a separate program from the customer-machine client and does not share a process with the customer machine's lock-screen UI.

## TODO

- [ ] Choose the UI approach (Ebitengine or Go HTTP web)
- [ ] Select an ID-card reader and integrate its SDK (a public-security-approved model)
- [ ] Real-name verification flow: read card → compare → allow / block
- [ ] Integrate with the public-security / culture & tourism audit system API
- [ ] Real-name card issuance and session start / end / machine switch / idle session
- [ ] Member registration, top-ups, and refunds
- [ ] Product sales and QR-code ordering
- [ ] Payments and shift-change reconciliation
- [ ] Integrate with the server API (no direct MySQL connection)
- [ ] Network-loss degradation and operation retries
- [ ] Cashier permissions and operation logs
- [ ] Verify that ID-card data is never written to local disk
