# Student invites (R3)

Backend contract. All routes sit under `/api`; every one except `POST /api/invites/verify` needs a Bearer token. Answers use the `models.APIResponse` envelope (`success`, `data`, `error`, `message`). Times are UTC strings like `2026-12-18T06:00:00Z`. Spec: GP-SPEC-001 sections 01, 10, 28 and 29.

## How an invite works

An instructor invites one student for one licence category by name and phone. GariPro texts the student a link `{APP_BASE_URL}/register?invite=<code>`; the instructor also gets the same link back once, to copy to WhatsApp. The code is 10 random characters from a secure source, from an alphabet without look-alike characters (no `0 O 1 I L`); only its SHA-256 hash is stored.

Attribution happens when the student starts a purchase, by phone and category, not by the code. `spo_purchase_start` looks for an `active`, unexpired invite whose phone equals the signed-in student's account phone and whose category equals the purchased one. When found, the new purchase gets `referrer_usr_id` (the inviting instructor), `invite_id` and `school_id` (the instructor's school when the invite was made). A forwarded link therefore attributes nothing to a student with a different phone. `spo_purchase_mark_paid` marks the invite `used` (with `used_at` and `purchase_id`) in the same transaction that sets the purchase `paid`; R4 then writes the instructor commission because `referrer_usr_id` is set. A failed purchase leaves the invite `active`.

Rules:

- The instructor must hold an `active` profile and the school of that profile must be `verified`. Otherwise `not_eligible`.
- The student phone is normalised like sign-up phones. It must not equal the instructor's own account phone (`self_invite`).
- The student must not already hold a `pending` or `paid` purchase of that category on the account with that phone (`already_owned`).
- Only one `active` unexpired invite may exist for a phone and category (`invite_exists`); this also stops a second instructor. The procedure checks it under an advisory lock on the phone and category. An expired `active` row stays `active` in the table and is ignored by every check once `expires_at` has passed.
- An instructor may create at most `INVITE_DAILY_MAX` invites a calendar day (Nairobi time); more is `daily_limit`.
- The invite lasts `INVITE_EXPIRY_DAYS` days from creation. `expired` is derived: an `active` row past `expires_at` shows as `expired` and frees the phone.
- The instructor can cancel their own `active` invite (status `cancelled`), which frees the phone. A `used` or `cancelled` invite cannot be cancelled again (`invite_not_active`).
- Sent invites stay valid if the instructor later loses school eligibility, until they expire (spec section 10).
- Creator invites come with R3b; licence expiry is not checked (the profile has no expiry column).

## Environment keys

Listed in `config/env.example.json` (both blocks), read when used; a missing, non-numeric or non-positive value uses the default.

| Key | Default | Meaning |
|---|---|---|
| `INVITE_EXPIRY_DAYS` | 7 | days an invite stays valid |
| `INVITE_DAILY_MAX` | 30 | invites one instructor may create a day |
| `RATE_LIMIT_INVITE_VERIFY_MAX` | 20 | public verify requests per window per client address |
| `RATE_LIMIT_INVITE_VERIFY_WINDOW_SECONDS` | 60 | the window |

## Permissions

| Permission | Roles |
|---|---|
| `invites.create` | instructor |
| `invites.read_own` | instructor |
| `invites.read_all` | admin |

Cancelling needs `invites.create` and ownership of the invite. The permission count goes from 35 to 38.

## Routes

`POST /api/invites` (`invites.create`) body `{ "student_name": "Jane Wanjiru", "phone": "0712345678", "category_code": "b1" }`. `student_name` 2 to 100 characters; the phone must be a Kenyan mobile number; `category_code` is lower case and an enabled `licence_categories` value. Answers 201 `data`: `{ invite_id, link, expires_at }`. `link` is returned only here. The SMS goes to the student; a failed SMS never fails the creation (the instructor still has the link). Errors: 422 `validation_failed` with `data.fields`, 422 `category_invalid`, 403 `not_eligible`, 422 `self_invite`, 409 `already_owned`, 409 `invite_exists`, 429 `daily_limit`.

`GET /api/invites/mine` (`invites.read_own`) query `status` (active, used, expired, cancelled), `limit` (default 50, max 200), `offset`; answers `{ invites: [Invite], count }`, newest first. `count` is the rows returned.

`POST /api/invites/:id/cancel` (`invites.create`) answers `{ invite_id, status: "cancelled" }`. Errors: 404 `invite_not_found` (also for another instructor's invite), 409 `invite_not_active`.

`GET /api/invites` (`invites.read_all`) query `status`, `instructor_id`, `limit`, `offset`; answers `{ invites: [Invite], count }` with `instructor_id` and `instructor_name` added.

`POST /api/invites/verify` (public, rate limited) body `{ "code": "ABCDEFGHJK" }` answers `{ student_first_name, category_code, category_label }`. It never returns the phone. Every failure is 404 `invite_invalid` (unknown, used, cancelled, expired or malformed code), so a caller cannot tell which.

`Invite`: `{ invite_id, student_name, student_phone_masked, category_code, category_label, status, expires_at, used_at, purchase_id, date_created }` where `status` is `active`, `used`, `expired` or `cancelled`, derived at read time. The phone is masked like the referral lists (`0712***606`). An unknown `status` filter on the list routes is 422 `validation_failed`.

## SQL contract (public schema)

Files: `db/schema/public/invite/350-tbl_student_invite.sql`, `400-invite_constraints.sql`, procedures and functions from `650`; `db/schema/public/billing/353-alter_purchase_invite.sql`, `402-fk_purchase_invite.sql`; replaced `651-spo_purchase_start.sql` and `652-spo_purchase_mark_paid.sql` (same signatures); permissions in `db/schema/rbac/850-seed_rbac.sql`.

`tbl_student_invite(invite_id SERIAL PK, code_hash VARCHAR(64) UNIQUE, instructor_usr_id INTEGER, school_id INTEGER, student_name VARCHAR(100), student_phone VARCHAR(500) (deterministic ciphertext), category_code VARCHAR(50), status VARCHAR(20) ('active','used','cancelled'), expires_at TIMESTAMP, used_at TIMESTAMP NULL, purchase_id BIGINT NULL, cancelled_at TIMESTAMP NULL, date_created, last_updated)`. A partial unique index on `(student_phone, category_code) WHERE status = 'active'` is NOT used (an expired row would block); the create procedure checks `status = 'active' AND expires_at > now` under an advisory lock on the phone and category instead. `tbl_purchase` gains nullable `invite_id BIGINT` and `school_id INTEGER`.

Procedures (OUT `p_result jsonb`, reasons in the JSON, as the R4 procedures):

- `spo_invite_create(IN p_instructor_usr_id INTEGER, IN p_student_name VARCHAR, IN p_student_phone VARCHAR, IN p_category_code VARCHAR, IN p_code_hash VARCHAR, IN p_expiry_days INTEGER, IN p_daily_max INTEGER, OUT p_result jsonb)` -> `{ok, reason ('not_eligible'|'self_invite'|'already_owned'|'invite_exists'|'daily_limit'|'category_invalid'), invite_id, expires_at}`.
- `spo_invite_cancel(IN p_invite_id BIGINT, IN p_instructor_usr_id INTEGER, OUT p_result jsonb)` -> `{ok, reason ('not_found'|'not_active')}`.
- `fnc_invite_verify(p_code_hash) -> jsonb` (`{student_first_name, category_code, category_label}` or NULL).
- `fnc_get_my_invites(p_usr_id, p_status, p_limit, p_offset)` and `fnc_get_invites(p_status, p_instructor_id, p_limit, p_offset)` -> jsonb arrays of the Invite shape (the Go layer masks the decrypted phone).
- `spo_purchase_start` additionally attaches the matching invite (see above); the result and errors are unchanged.
- `spo_purchase_mark_paid` additionally sets the invite `used`; repeating it changes nothing.

Every write procedure calls `spo_audit_log_write` with ids only: `invite_create`, `invite_cancel`, `invite_used`.

## Go contract

- `auth/invite.go`: `GenerateInviteCode()`, `HashInviteCode(code)`, `ValidInviteCodeFormat(code)`.
- `models/invite.go`; `services/invite_service.go`: `CreateInvite(ctx, instructorID, req)`, `GetMyInvites`, `CancelInvite`, `GetInvites`, `VerifyInvite`; `services/invite_errors.go` (typed errors, `InstructorError`s as the purchase errors).
- `controllers/invite_controller.go`; `routes/invite_routes.go` (`RegisterInviteRoutes`).
- The student phone is encrypted by the db layer under the names `student_phone` and `p_student_phone`; results of OUT-parameter procedures are decrypted in Go.
