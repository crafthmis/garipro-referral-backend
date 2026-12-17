# Instructor Referral Service

Standalone Go service for the GariPro instructor referral program.
An instructor refers another instructor; when the referred instructor qualifies, the referrer is paid out by M-Pesa.

## Open design decisions
- Qualification rule for a reward (joins, completes profile, teaches N sessions, first paid month?).
- Reward amount (fixed or tiered), caps per instructor, and fraud checks (self-referral, duplicate phone or document ID).
- Payout rail: the existing M-Pesa gateway is STK push (collect money) only. Paying out needs M-Pesa B2C, which is a separate integration.
- How this service learns about events from lms-garipro-backend (webhook, shared signed JWT, or polling).
- Which database (own PostgreSQL, stored procedures only, like the LMS).

## Layout
cmd/server (entrypoint), internal/config, internal/http, internal/store, db/schema.

Run: `go run ./cmd/server` (default port 3610, `/health`).
