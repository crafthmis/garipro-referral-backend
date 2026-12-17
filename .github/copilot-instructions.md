# GariPro Referral Backend — Coding Instructions

Imported from the LMS backend standards (`lms-garipro-backend/.github/copilot-instructions.md`). The code construct follows the LMS **end to end**. The only parts of the LMS that do not apply are the tenant ones: this system is **single tenant (GariPro itself)** with **one public schema, no tenants, no tenant hash, no `TENANT_ALIAS`, no per-school schemas or databases**. Driving schools are ordinary rows in the school registry, never tenants.

If a referral need cannot follow the pattern, stop and re-plan. Do not improvise a new pattern.

## Project overview

Separate system from the LMS: instructor referral platform (spec GP-SPEC-001). Instructors invite students by one-time codes, students pay per licence category, and instructors and content creators earn commission paid by M-Pesa.

**Stack:** Go · Gin · GORM + pgx · PostgreSQL (stored procedures only) · AES-256-CBC field encryption · JWT auth issued by this service
**Module:** `referral.garipro.com` · **Default port:** `3610` · **Schema:** `public` only
**Roles:** `student`, `instructor`, `content_creator`, `admin` (one primary role per user, plus rows in `tbl_user_role`). Finance, staff permissions and schools-by-API-token are not roles.

---

## Architecture

Strict layers, do not skip any:

```
routes/ → controllers/ → services/ → db/
```

| Layer | Role |
|---|---|
| `routes/` | Route registration. `SetupRouter` in `routes/routes.go` calls one `Register*Routes` function per domain (`school_routes.go`, `instructor_routes.go` …) |
| `controllers/` | Thin Gin handlers: extract params, call a service, answer `APIResponse` |
| `services/` | All business logic. Calls `db.CallFunctionWithOptions()` or `db.CallProcedure()` |
| `models/` | Every request struct, result struct and response type, plus the `APIResponse` envelope. **No `requests/` or `responses/` folders** |
| `db/` | GORM connection, encryption, stored procedure helpers, SQL under `db/schema/<domain>/` |
| `utils/` | `gin.HandlerFunc` factories (JWT, RBAC) and CORS |
| `auth/` | Cycle-free utilities: password hashing, OTP, identifiers, email, SMS, M-Pesa gateway client. Imports neither `utils` nor `services` |

## Database rules

- **No raw SQL from Go.** All access goes through `db.CallFunctionWithOptions()` (reads) and `db.CallProcedure()` / `db.CallProcedureWithMultipleResults()` (writes and OUT parameters).
- Parameters are `[]db.OrderedParam{{Name: "p_foo", Value: bar}}`. Order matters.
- Choose the return type: `db.ReturnTypeStruct`, `db.ReturnTypeJSON` or `db.ReturnTypeScalar`.
- Encrypted parameters are handled by `db.InitializeEncryption()` from the name lists in `db/common.go`. Never encrypt by hand. Today: `p_email`, `p_phone`, `p_national_id_number`, `p_instructor_licence_number` and the matching result keys. A new sensitive field is added to that list, and its value is normalised in Go **before** it reaches the db layer.
- The deterministic encryption means equal values give equal ciphertext, so uniqueness and lookups compare ciphertext. Never send the plain value under another parameter name.

### SQL object naming

| Type | Prefix | Example |
|---|---|---|
| Table | `tbl_<domain>_` or `tbl_<noun>` | `tbl_school_registry` |
| Stored procedure | `spo_<domain>_` | `spo_school_propose` |
| Function | `fnc_<domain>_` | `fnc_school_search` |
| Parameter | `p_` | `p_school_id`, `p_actor_id` |

All SQL names are lowercase with underscores. Never camelCase or PascalCase.

### Audit timestamps (mandatory on every table)

Every `CREATE TABLE` ends with these two columns, in this order:

```sql
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
```

- Never use `created_at`, `added_at` or similar instead. Never nullable.
- INSERT procedures set both to `CURRENT_TIMESTAMP`. UPDATE procedures always set `last_updated = CURRENT_TIMESTAMP`.
- GET functions return both in the JSON. Go result structs carry `DateCreated string \`json:"date_created"\`` and `LastUpdated string \`json:"last_updated"\``.

### Schema file numbering (`db/schema/<domain>/`)

- `350-` table definitions
- `400-` foreign keys, constraints, unique indexes
- `650-` stored procedures and functions
- `850-` seed data

Files are applied in global numeric order. Use `IF NOT EXISTS` and `CREATE OR REPLACE`. **Never add or uncomment `DROP TABLE` or other destructive DDL without explicit permission.** Preserve data.

### Error signalling from SQL

Procedures raise a code word as the message with an HTTP-class SQLSTATE: `P0404` not found, `P0403` forbidden, `P0409` conflict, `P0422` validation, `22023` invalid argument. Services map these to typed errors (`services/<domain>_errors.go`) and one `respond<Domain>Error` helper in the controller answers status, code and data.

## Code style

- **Files:** `snake_case` (`school_service.go`). **Exports:** `PascalCase`.
- **Errors:** wrap with `fmt.Errorf("context: %w", err)`. Controllers map unexpected errors to 500 `APIResponse{Success: false, Error: ..., Message: err.Error()}`.
- **Context:** pass `*gin.Context` straight from controller to service to db. Never `c.Request.Context()`.
- **Every handler answers `models.APIResponse`** (`success`, `data`, `error`, `message`). Never bare JSON or raw maps. Result fields use `snake_case` JSON tags.
- **Package-level functions only.** No structs with receivers, no dependency injection, no `New*()` constructors, no service registry.

## Controller pattern

```go
func CreateEntity(ctx *gin.Context) {
    var req models.CreateEntityRequest
    if err := ctx.ShouldBindJSON(&req); err != nil {
        ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
        return
    }
    result, err := services.CreateEntity(ctx, req) // ctx, never ctx.Request.Context()
    if err != nil {
        respondEntityError(ctx, err, "Failed to create entity")
        return
    }
    ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: result, Message: "Entity created"})
}
```

## Service pattern

```go
func GetEntities(ctx context.Context) ([]models.Entity, error) {
    var results []models.Entity
    opts := db.ResponseOption{ReturnType: db.ReturnTypeJSON}
    if err := db.CallFunctionWithOptions(ctx, "fnc_get_all_entities", []db.OrderedParam{}, &results, opts); err != nil {
        return nil, fmt.Errorf("failed to fetch entities: %w", err)
    }
    return results, nil
}

func CreateEntity(ctx context.Context, req models.CreateEntityRequest) error {
    params := []db.OrderedParam{{Name: "p_name", Value: req.Name}, {Name: "p_actor_id", Value: req.ActorID}}
    return db.CallProcedure(ctx, "spo_create_entity", params)
}
```

## Adding a feature (mandatory order, database first)

1. SQL in `db/schema/<domain>/` (tables 350, constraints 400, procedures 650, seeds 850).
2. Models in `models/<domain>.go`.
3. Errors in `services/<domain>_errors.go`.
4. Service in `services/<domain>_service.go`.
5. Controller in `controllers/<domain>_controller.go`.
6. Routes in `routes/<domain>_routes.go`, registered from `routes/routes.go`, each route behind `utils.RequirePermission`.
7. Tests under `tests/<package>/`.

**Do not:** create `requests/` or `responses/` folders, add `New*Service()` constructors, pass `c.Request.Context()`, import `utils/` from `services/`, or call `utils.GenerateToken` from a service (token generation belongs in controllers).

## Auth and permissions (LMS permission model)

- `utils.JWTWithRBACMiddleware()` validates the Bearer token, then reads the user's enabled flag and role **from the database on every request** (the token's role is ignored). A disabled user gets 401 `account_disabled`.
- `utils.RequirePermission("resource", "action")` asks `fnc_check_user_action` whether the user's role holds `resource.action`. Roles and permissions are rows (`tbl_role`, `tbl_permission`, `tbl_role_permission`, `tbl_user_role`), seeded by SQL under `db/schema/rbac/850-*`.
- Login is OTP only. Codes come from `crypto/rand`, only an HMAC hash is stored, 5 minute expiry, 5 wrong tries lock the account for 15 minutes, 5 sends per hour. Unknown and disabled accounts get a generic success on send. There is no default dev OTP. The only fixed code is the guarded test code `OTP_TEST_CODE` (six digits, honoured only when `GO_ENV` is `development`, ignored in production; with it no email or SMS is sent, and it is set by the developer in their own `config/env.json`, never committed).
- Token generation is called from controllers only.

## Config and environment

- `config/env.json` is gitignored and **must never be committed**. `config/env.example.json` is tracked and holds placeholders only, never a real key or secret.
- `"development"` and `"production"` blocks. `GO_ENV` selects (default production). `PORT` sets the port (default `3610`). CLI flags `-env` and `-port` override.
- Payment, MinIO, SMTP and SMS settings are copied from the LMS under the same names. The referral system uses its own MinIO bucket `garipro-referral`.
- **Tunable values are config, not constants.** A number an operator may need to change without a rebuild (rate limits, one-time-code and token lifetimes and attempt caps, timeouts, size and page limits, retry and batch settings) is an environment key, not a hard-coded `const`. Read it with `config.EnvInt(key, default)` when it is used, never in a package-level variable (those are set before `config.EnvSetup` loads `env.json` and would always hold the default). A missing, non-numeric or non-positive value falls back to the default, so a new key never stops the server and a typo never turns a limit off. Name keys `AREA_SETTING_UNIT` (for example `OTP_TTL_SECONDS`, `RATE_LIMIT_STUDENT_REGISTER_MAX`), list every new key with its default in `config/env.example.json` in both blocks, and document it in the matching `docs/` page. Never edit `config/env.json`. Values that mirror a database column width or a fixed format (field length caps, token length, OTP code length) stay constants, and a value the database owns stays in the database until a plan changes its procedure. New code with a tunable number must follow this from the start.
- Outside production the live M-Pesa gateway host is refused unless `MPESA_ALLOW_REAL_GATEWAY=true`. **Tests must never reach the real gateway, send real SMS or send real email**; swap the hooks.

## Commands

```powershell
go build ./...                                  # compile check
go vet ./...
go run ./cmd/server -env development            # run
go test ./tests/... -count=1                    # tests
docker exec -i postgresdb psql -U postgres -d garipro_referral   # psql is not on the host
```

## Tests

- Tests live under `tests/<package>/` as external packages (`package services_test`). Shared helpers (`OpenDB`, the rolled-back transaction, `RepoPath`) are in `tests/testutil`. Production code carries no test-only exports. No test sits beside the code.
- Locate repo files with `testutil.RepoPath(...)`, never a `../` path, so a database test cannot skip silently.
- Hook seams (`Set...ForTest`) replace the gateway, the notice sender and file storage.

## Gotchas

- `services/` never imports `utils/`; use `auth/`.
- `*gin.Context` goes through unchanged, because the db helpers and middleware read values from it.
- A merge of schools is final. A school edit, a suspension and an application edit each record a reason.
- Identity files are stored in MinIO under random keys; the storage key is never returned to a client, only a short-lived signed link.
