# Instructor onboarding API contract (checklist items 11-23, 25-31; referral-only sign-up and lists of values added 2026-12-17)

Single source of truth shared by the backend and the frontend. All answers use the `APIResponse` envelope `{success, data, error, message}`. JSON keys are snake_case. Errors: `error` is the code word, `data.code` repeats it, validation errors are 422 `validation_failed` with `data.fields = [{field, message}]`; a validation code raised by the database answers the same way (422 `validation_failed` with `data.fields`). A change that changes nothing is 422 `no_change`. Unauthenticated 401, no permission 403 `{error:"Insufficient permissions", required_permission}`, disabled account 401 `account_disabled`.

## Permission catalogue (`resource.action`)
- content_creator and admin: `schools.create`, `schools.verify`, `schools.edit`, `schools.merge`, `applications.read`, `applications.edit`, `applications.approve`, `applications.reject`, `applications.read_files`, `instructors.create`, `instructors.read`, `instructors.suspend`, `instructors.reinstate`, `instructors.change_placement`, `referrals.create`, `referrals.read_all`, `referrals.revoke`
- admin only: `staff_users.create`, `payments.read_all`, `payments.read_stuck`, `payments.resolve` (settle a stuck M-Pesa payment: `POST /api/payments/mpesa/:paymentId/resolve`), `lov.manage` (edit the lists of values)
- instructor: `instructors.read_own`, `instructors.change_own_school`, `instructors.change_own_branch`, `referrals.create`, `referrals.read_own`

## Auth
- `GET /api/auth/permissions` (JWT) -> `{role: string, permissions: string[]}`
- Login is OTP only (`/api/auth/otp/send`, `/api/auth/otp/verify`); there is no password login.

## Public
- `GET /api/lov/:type` -> bare array of the enabled values of a list; `type` is `identification_documents`, `application_documents` or `counties` (404 `lov_type_not_found`). Value: `{lov_id, type, code, name, description|null, enabled, metadata}`. `code` is the stable key (lower case letters, digits, underscore) and never changes.
  - `identification_documents` (ID types; seeded `national_id`, `passport`, `alien_id`): metadata `{pattern, hint}`. `pattern` is a regular expression the normalised number must match (national_id `^[A-Z0-9]{5,20}$`, passport `^[A-Z0-9]{6,15}$`, alien_id `^[A-Z0-9]{5,20}$`).
  - `counties` (the 47 counties of Kenya; seeded with codes `001` to `047`, `name` = the county name, e.g. `047` Nairobi, `022` Kiambu): metadata `{display_name, sort_order}`. The `code` is what a school or an application stores as its county; the `name` is what is shown. Editable through `lov.manage` like the other lists (rename, switch off, add). A county switched off leaves this public list, but schools that already use it keep it and still show its name.
  - `application_documents` (the uploads; seeded `id_front`, `id_back`, `licence`, `photo`): metadata `{mandatory: boolean, image_only: boolean, max_bytes: number, formats: ["jpeg","png","pdf"]}`. A file's `kind` is the document type `code`.
- `POST /api/referrals/verify` (no JWT) body `{token, contact, id_type, id_number}`. `token` is the `ref` value of the link (the plain 43 character token of the emailed link; the server hashes it); `contact` is the email or phone the referral was sent to (either one the referrer entered); the ID is compared after the same cleaning as when stored. 200 -> `{apply_token, expires_in_seconds: 1800, prefill: {first_name|null, email|null, phone|null, id_type, id_number}}`.
  Errors, all generic about which part failed: 404 `link_invalid` (unknown, used, expired or revoked link); 422 `referral_mismatch` (`data.attempts_left`); 423 `referral_locked` (five wrong tries lock the link for good; a new referral is needed).
  Rate limit: one client address may make 20 of these requests a minute by default (fixed window from its first request); the limit and the window are the settings `RATE_LIMIT_REFERRAL_VERIFY_MAX` (20) and `RATE_LIMIT_REFERRAL_VERIFY_WINDOW_SECONDS` (60), read when the server starts. A missing, non-numeric or non-positive value uses the default. The next one answers 429 `rate_limited` with a `Retry-After` header (seconds) and `data.retry_after_seconds`, before the link is looked at, so it is never counted as a wrong try. The counters are in memory (they restart with the server and are per instance). The client address is the socket address unless the request comes from a proxy listed in the `TRUSTED_PROXIES` setting (comma separated, empty = none; production example `127.0.0.1,::1` for Caddy on the same host; a proxy that reaches the server over IPv6 loopback needs `::1` listed, and the listed address must be the one the proxy actually connects from), which is then trusted to send it in `X-Forwarded-For`; set it, or every visitor behind the proxy shares one allowance.
- `POST /api/instructor-applications` multipart/form-data. Open sign-up is CLOSED: the form must carry `apply_token` (from verify); without a valid one the answer is 403 `referral_required`. The ID type, the ID number and the verified contact come from the referral (form values for them are ignored). Text fields: `first_name`, `last_name`, `email`, `phone` (the contact the referral did not carry is required from the applicant), `licence_number`, `branch_text` (optional), and EITHER `school_id` OR `new_school_name` + `new_school_county` (the county CODE of the counties list, e.g. `047`; + optional `new_school_town`, `new_school_licence_number`). Files: one per document type, the form field named by its `code`; every mandatory type is required; format, image-only and size rules come from the type's metadata.
  201 -> `{application_id, status:"pending", linked:boolean}`; the referral becomes `used` in the same transaction.
  Errors: 403 `referral_required`; 422 `validation_failed`; 422 `invalid_county` (the county is not the code of an enabled county: "Choose a county from the list"); 409 `licence_taken` (message tells the applicant to contact GariPro support, never names an owner), 409 `contact_taken` (`data.field` = `email` or `phone`; a pending application of another person blocks a clashing licence, email or phone as well as an instructor does); 413 `file_too_large`; 415 `unsupported_file_type`; 503 `storage_unavailable`.

## Referrals (permission in brackets)
- `POST /api/referrals` [referrals.create] body `{id_type (code), id_number, email?, phone?, first_name?}`, at least one of email or phone. The one-time link `{APP_BASE_URL}/apply?ref=<token>` is sent to the referred person by email and SMS; the referrer never sees it. The token is made by the database (32 random bytes, base64url, 43 characters), only its SHA-256 is stored, and the plain token is used once to build the link: it is never returned by any API response, never stored in the clear and never written to the logs. 201 -> `{referral_id, status:"open", expires_at, replaced: boolean, notified: {email: boolean, sms: boolean}}`. Creating again for the same ID revokes the earlier open referral and issues a new link (`replaced`: true); that is also how a link is resent.
  Errors: 422 `validation_failed`; 409 `already_instructor` (the ID already belongs to an instructor; never names them); 429 `referral_limit` (an instructor may have 20 open referrals at once; staff are not limited).
- `GET /api/instructors/me/referrals?status=&limit=&offset=` [referrals.read_own] -> `{items:[Referral], total, limit, offset}` (the signed-in instructor's own referrals).
- `GET /api/staff/referrals?status=&q=&limit=&offset=` [referrals.read_all] -> `{items:[Referral], total, limit, offset}` (all referrals).
- `POST /api/staff/referrals/:id/revoke` [referrals.revoke] -> Referral. 404 `referral_not_found`, 409 `referral_not_open`.

Referral object: `{referral_id, status:"open"|"used"|"expired"|"revoked"|"locked", id_type, id_type_name, email_masked|null, phone_masked|null, first_name|null, referrer_usr_id, referrer_name, expires_at, used_at|null, application_id|null, date_created}`. The ID number and the link are never returned; contacts are masked (`j***@example.com`, `0712***606`). `expired` is an open referral past `expires_at`.

## Lists of values (admin)
- `GET /api/admin/lov/:type` [lov.manage] -> bare array including disabled values.
- `POST /api/admin/lov/:type` [lov.manage] body `{code, name, description?, enabled?, metadata}` -> 201 value. 409 `lov_exists`; 422 `validation_failed` (metadata must hold the keys listed above for the type).
- `PUT /api/admin/lov/:type/:lovId` [lov.manage] body `{name?, description?, enabled?, metadata?}` -> value. The `code` cannot change. 404 `lov_not_found`.

## Application object (staff)
```
{application_id, first_name, last_name, email, phone, id_type, id_type_name, national_id_number (the number of that ID type), licence_number,
 school_id|null, school_name|null, new_school:{name,town,county (code),county_name|null,licence_number}|null, branch_text|null,
 status:"pending"|"approved"|"rejected", decision_reason|null, decided_by|null, decided_by_name|null, decided_at|null,
 linked_usr_id|null, files:[{file_id, kind: a document type code, file_name, mime_type, size_bytes}],
 date_created, last_updated}
```
Detail adds `edits:[{edited_by, edited_by_name, reason, fields:string[], date_created}]` and `related:[{application_id, status, date_created}]` (other applications with the same ID number).

## Staff (content_creator or admin; permission in brackets)
- `GET /api/staff/applications?status=&q=&limit=&offset=` [applications.read] -> `{items:[Application], total, limit, offset}`
- `GET /api/staff/applications/:id` [applications.read] -> Application + edits + related
- `PUT /api/staff/applications/:id` [applications.edit] body `{reason (required, 1-500), first_name?, last_name?, email?, phone?, national_id_number?, licence_number?, school_id?, new_school?:{name,town?,county (code),licence_number?}, branch_text?}` -> Application. Pending only, else 409 `application_not_pending`. The applicant is told by email and SMS.
- `POST /api/staff/applications/:id/approve` [applications.approve] -> `{application_id, status:"approved", usr_id, linked}`. 409 `application_not_pending`.
- `POST /api/staff/applications/:id/reject` [applications.reject] body `{reason (1-500)}` -> `{application_id, status:"rejected"}`
- `GET /api/staff/applications/:id/files/:fileId/link` [applications.read_files] -> `{url, expires_in_seconds}` (signed, 5 minutes; never a storage key)
- `POST /api/staff/instructors` [instructors.create] multipart, same fields and files as the public sign-up but no `apply_token`; the ID is given as `id_type` (code, default `national_id`) + `national_id_number` -> 201 `{application_id, usr_id, status:"approved"}` (submit then approve at once)
- `GET /api/staff/instructors?status=active|suspended&q=&limit=&offset=` [instructors.read] -> `{items:[Instructor], total, limit, offset}`
- `GET /api/staff/instructors/:id` [instructors.read] -> Instructor + `applications:[Application]`, `status_events:[{action:"suspend"|"reinstate", reason, source, acted_by, acted_by_name, date_created}]`, `placement_changes:[{old_school_id, old_school_name, new_school_id, new_school_name, old_branch_text, new_branch_text, changed_by, changed_by_name, reason|null, date_created}]`
- `POST /api/staff/instructors/:id/suspend` [instructors.suspend] body `{reason (1-500), source (1-300)}` -> Instructor. 409 `already_suspended`.
- `POST /api/staff/instructors/:id/reinstate` [instructors.reinstate] body `{reason (1-500), source (1-300)}` (both required, as for suspend) -> Instructor. 409 `not_suspended`.
- `PUT /api/staff/instructors/:id/placement` [instructors.change_placement] body `{reason (1-500), school_id? | new_school?, branch_text?}` -> Instructor. `branch_text`: absent keeps the branch (it is cleared when the school changes), `""` clears it, text sets it. 422 `no_change` when nothing changes.
- `POST /api/staff/users` [staff_users.create] body `{first_name, last_name, email, phone}` -> 201 `{usr_id, role:"content_creator"}`. 409 `contact_taken`.

Instructor object: `{usr_id, first_name, last_name, email, phone, id_type, national_id_number, licence_number, school_id, school_name, school_county|null (code), school_county_name|null, branch_text|null, status:"active"|"suspended", date_created, last_updated}`.

## Schools (existing paths kept; now content_creator or admin)
- A school stores its county as the county CODE of the `counties` list (`county`, e.g. `047`); every school object also carries `county_name` (the current name of that county, resolved on every read, also when the county was later switched off or renamed; `null` only when the code is not in the list at all). `county` is empty-refused (422 `county_required`) and anything but the code of an enabled county is 422 `invalid_county` ("Choose a county from the list"; `POST /api/schools`, `PUT /api/admin/schools/:id` when the county changes, `PUT /api/instructors/me/school` and the staff placement with a new school, `PUT /api/staff/applications/:id` with a new school). There is no county length check any more.
- Public reads unchanged: `GET /api/schools/search?q=&county=` (`county` filters by the county CODE) -> bare array, `GET /api/schools/:id` -> school fields flat + `branches`, `GET /api/schools/:id/branches` -> bare array.
- `POST /api/schools` [schools.create]: instructors no longer allowed.
- `GET /api/admin/schools?status=&limit=&offset=` [schools.verify] -> `{items, total, limit, offset}`; `POST /api/admin/schools/:id/verify` [schools.verify]; `POST /api/admin/schools/:id/merge {into_school_id}` [schools.merge] (final; instructors move to the target and are told by email and SMS).
- NEW `PUT /api/admin/schools/:id` [schools.edit] body `{reason (1-500), name?, town?, county?, licence_number?}` -> School. 404 `school_not_found`, 409 `school_exists` (`data.school_id` = the clashing school), 409 `school_merged`. Tells the instructor who entered the school.
- The branch routes are unregistered.

## Instructor self (permission in brackets)
- `GET /api/instructors/me` [instructors.read_own] -> Instructor + `applications:[Application]` + `placement_changes`
- `GET /api/instructors/me/applications/:id/files/:fileId/link` [instructors.read_own] -> `{url, expires_in_seconds}`; 404 when not their application
- `PUT /api/instructors/me/school` [instructors.change_own_school] body `{school_id? | new_school?, branch_text?}` -> Instructor (clears the branch unless `branch_text` is given)
- `PUT /api/instructors/me/branch` [instructors.change_own_branch] body `{branch_text: string|null}` -> Instructor; no reason needed
- `GET /api/instructors/me/referrals` [referrals.read_own]: see Referrals.

## Rules
- Licence number: stored UPPER CASE with spaces, hyphens and slashes removed (`rtl-90211`, `RTL 90211/` and `RTL90211` are the same number); valid when 3-30 characters of A-Z0-9 after that.
- ID number: stored with whitespace removed and in upper case, and must match the `pattern` of its ID type (national ID: 5-20 characters of A-Z0-9). The column keeps the name `national_id_number` and holds the number of whatever ID type is used. Duplicate people are matched on the number alone; the type is stored but not part of the match.
- Lists (applications, instructors, schools, status events, placement changes, payments, referrals) are newest first.
- Paged lists (`limit`, `offset`): a `limit` of 0 or none sent means NO limit (every row; the answer carries `limit: 0`); a positive `limit` is capped at 200.
- A pending application also blocks another person's application or sign-up with the same licence, email or phone (409 `licence_taken` / `contact_taken`), not only an instructor does.
- Referral links last 7 days and work once; five wrong verification tries lock a link for good. An apply token lasts 30 minutes. Staff create instructors directly with no link. The referrer is recorded; no commission is paid for instructor referrals yet.

## Tunable settings

These values are environment keys (listed in `config/env.example.json`, both blocks), read when they are used. A missing, non-numeric, zero or negative value uses the default, so a mistyped key never turns a limit off. A change needs a server restart. The one-time-code length stays six digits, and the referral link lifetime (7 days) and wrong-try cap (5) are set inside the database procedures, not here.

| Key | Default | Meaning |
|---|---|---|
| `OTP_TTL_SECONDS` | 300 | how long a one-time code is valid |
| `OTP_MAX_ATTEMPTS` | 5 | wrong tries on one code before it locks |
| `OTP_LOCK_SECONDS` | 900 | how long a locked code stays locked |
| `OTP_MAX_SENDS_PER_HOUR` | 5 | codes that may be sent to one account in an hour |
| `APPLY_TOKEN_TTL_SECONDS` | 1800 | how long the sign-up token lasts after the link check |
| `RATE_LIMIT_REFERRAL_VERIFY_MAX` / `_WINDOW_SECONDS` | 20 / 60 | link check requests per client address per window |
| `RATE_LIMIT_STUDENT_REGISTER_MAX` / `_WINDOW_SECONDS` | 20 / 60 | student sign-up requests per client address per window |

### Test sign-in code (development only)

`OTP_TEST_CODE` is a six-digit string, empty by default (off). It is read as text when a code is requested and counts only when `GO_ENV` is `development`; in production, or when empty, not six digits or not numeric, it is ignored and every code stays random. With it active, `POST /api/auth/otp/send` stores that code in place of a random one and sends no email or SMS (the server logs only the user id), and `POST /api/auth/otp/verify` accepts it. Hashing, expiry, the wrong-try lock and the hourly send limit apply as for any code. Set it in your own `config/env.json`; `config/env.example.json` shows `123456` in the development block and an empty value in production. At startup the server logs a warning when the key is active, or when it is set but ignored.

The SMS and email text show the code lifetime in whole minutes, so a lifetime that is not a whole number of minutes is shown rounded down.
