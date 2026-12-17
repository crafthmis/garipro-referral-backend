# GariPro Referral Platform: Backend

Standalone Go (Gin) + PostgreSQL service for the instructor referral platform (spec GP-SPEC-001 v0.9).
It is a separate system from the LMS: its own users, auth (random one-time codes), payments, course access,
commissions and payouts. Frontend: `d:\Coding\ReactProject\garipro-referral-frontend` (Next.js).

Single Postgres schema (no tenants). Money is numeric(12,2). Ledger rows are append-only.

## Build order (spec section 04)
R0 auth with random OTP, R1 school registry, R2 student signup + M-Pesa STK payment, R2b installments,
R3 instructor onboarding + invites, R3b content creators, R4 commission ledger + Friday batches, R5 B2C payouts
(a separate worker process, the only holder of Safaricom credentials). R6 to R18 are post-MVP.

## Decisions needed because this is not built on the LMS
The spec assumed the LMS provided JWT, vouchers, M-Pesa STK, notifications and video playback. Here each must be
built or integrated: auth/OTP, SMS + email, STK push, course content and video hosting, access rules.

Run: `go run ./cmd/server` (port 3610, `/health`).
