# CLAUDE.md — GariPro Referral Backend

Go REST API for the GariPro instructor-referral platform. A **separate system** from the LMS (`lms-garipro-backend`): own repo, own database (`garipro_referral`), own port `3610`, **single tenant (GariPro itself), public schema only, no tenants**. Driving schools are registry rows, not tenants. Frontend: `garipro-referral-frontend` (port 3611).

## Coding Patterns (single source of truth)

All coding patterns, layer rules, naming, the mandatory controller/service/model/route/SQL templates, the permission model, config rules and gotchas are in the instructions below. They are the LMS standards, with the tenant parts removed. Follow them exactly:

@.github/copilot-instructions.md

The rules most often broken:
- **Stored procedures only.** Never raw SQL from Go. Use `db.CallFunctionWithOptions()` and `db.CallProcedure()`.
- **Pass `*gin.Context` directly** controller to service to db. Never `c.Request.Context()`.
- **Package-level functions everywhere.** No structs, receivers, DI or `New*()` constructors in controllers or services.
- **SQL first**, then models, service, controller, route, tests.
- **Tunable numbers are config.** Rate limits, lifetimes, attempt caps, timeouts and page limits are env keys read with `config.EnvInt` at use time, with a default and an entry in `config/env.example.json`; never a new hard-coded `const` (see Config and environment).
- **Every route behind `utils.RequirePermission`**; every handler answers `models.APIResponse`.

Safety rules:
- Never add or uncomment `DROP TABLE` or other destructive DDL without explicit permission. Use `IF NOT EXISTS`.
- `config/env.json` is never committed. No real secrets in tracked files.
- Never reach the real M-Pesa gateway, real SMS or real email from a test.

## RIPER Protocol

Work is driven with the RIPER-5 workflow (Research, Innovate, Plan, Execute, Review), invoked with `/riper <mode>`.
- While a RIPER session is active, begin every response with `[MODE: <NAME>]`.
 - Playwright and other live browser checks belong to REVIEW mode and run only when the user asks for them; EXECUTE runs static checks only (build, vet, tests, tsc, lint).
- Never write or edit code outside EXECUTE mode. EXECUTE implements only the approved checklist; any deviation returns to PLAN.
- The state, the approved checklist and the decisions for this system are kept in the LMS repo's `memory_bank/` (`state.md`, `activeContext.md`, `progress.md`) while both projects are worked from one session.

## Layout

```
cmd/server/       main entry
auth/             password, OTP, identifiers, email, SMS and M-Pesa clients
controllers/ routes/ services/ models/ utils/
db/               connection, encryption, helpers; db/schema/<domain>/ SQL
config/           env.example.json (tracked), env.json (ignored)
tests/            auth, db, models, services, utils, routes, testutil
docs/             payments.md and other notes
```
