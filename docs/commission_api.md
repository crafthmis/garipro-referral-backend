# Commissions, payouts and refunds (R4)

Backend contract. All routes sit under `/api` and need a Bearer token. Every answer uses the `models.APIResponse` envelope (`success`, `data`, `error`, `message`). Money is in KES with two decimals. Dates and times are UTC strings like `2026-12-18T06:00:00Z`. B2C sending is R5; in R4 an admin marks each payout paid by hand.

## How money moves

A paid purchase writes commission rows in the same database transaction as `spo_purchase_mark_paid`:

- a `referral` row for the instructor in `tbl_purchase.referrer_usr_id` (when set), net KES 200;
- a `revenue_share` row for the content creator in `tbl_purchase.creator_usr_id` (when set), net KES 100.

`referrer_usr_id` and `creator_usr_id` stay empty until the invite (R3) and content (R3b) work sets them, so a purchase without them writes no row.

The earner receives the net amount. GariPro pays withholding tax (WHT) on top: `gross = round(net / (1 - wht_rate / 100), 2)` and `wht_amount = gross - net`. At 5%, an instructor row is net 200.00, gross 210.53, WHT 10.53; a creator row is net 100.00, gross 105.26, WHT 5.26. The rates in force on the payment day are copied onto the row. Net amounts, the WHT rate and the hold days are dated rows of `tbl_rate` (`commission_instructor`, `commission_creator`, `wht_rate`, `commission_hold_days`); the value in force is the row with the latest `effective_from` on or before the day (`fnc_get_rate`).

Commission statuses: `held` (written at payment, `hold_until` = payment time + `commission_hold_days`, 7), `payable` (the daily sweep found `hold_until` passed and the purchase still paid), `batched` (in a Friday batch payout), `paid` (the payout was marked paid), `reversed` (the purchase was refunded while `held` or `payable`; no money moves). A `clawback` row is a negative `payable` row written when a purchase is refunded after its commission was `batched` or `paid`; it is netted off the earner's next payout.

Rows in `tbl_commission` and `tbl_payout` are never deleted, and a `paid` row is never changed (database triggers refuse both).

## The Friday batch

`spo_payout_batch_build` runs once per Friday date (a second run for the same date changes nothing). It stops with `paused_switch` while the setting `payouts_paused` is `true`. For each earner it adds up all `payable` rows (including clawbacks). The earner is paid only when all of these hold; otherwise the rows stay `payable` and roll to the next Friday and the earner counts in `held_back_count`:

- the earner has a payout detail row with `verified = true`, an M-Pesa number and a KRA PIN;
- `payout_hold_until` is empty or passed (72 hours after a number change);
- no more than `p_spike_sales` referral rows of that earner were created on any one day among the rows being paid (a sales spike keeps those rows back);
- the total is at least `p_min_amount` (KES 1,000).

If the sum of the payouts would exceed `p_cap_amount` (when above 0), nothing is batched, the batch is saved as `paused`, and finance is alerted by email. Otherwise one `tbl_payout` row per earner is created (`pending`, with the number copied from the payout detail) and its commission rows become `batched`. `wht_due_date` of the batch is five working days after the Friday date. The Friday job emails a summary to `PLATFORM_ALERT_EMAIL`.

Marking a payout paid (with the M-Pesa reference) sets its commission rows `paid`. Marking it failed returns the rows to `payable` for the next Friday. When every payout of a batch is `paid` or `failed` the batch becomes `closed`.

## Environment keys

Listed in `config/env.example.json` (both blocks), read when used; a missing, non-numeric or non-positive value uses the default.

| Key | Default | Meaning |
|---|---|---|
| `PAYOUT_MIN_KES` | 1000 | smallest payout; less rolls over |
| `PAYOUT_WEEKLY_CAP_KES` | 500000 | a batch above this pauses and alerts |
| `PAYOUT_SPIKE_SALES_PER_DAY` | 20 | referral sales in one day above which the rows are held back |
| `PAYOUT_NUMBER_CHANGE_HOLD_HOURS` | 72 | payout hold after a payout number change |
| `PAYOUT_BATCH_HOUR` | 6 | hour (Nairobi time) from which the Friday job builds the batch |
| `COMMISSION_JOB_INTERVAL_SECONDS` | 3600 | how often the sweep and Friday jobs wake up |

## Permissions

| Permission | Roles |
|---|---|
| `commissions.read_own` | instructor, content_creator |
| `payout_details.manage_own` | instructor, content_creator |
| `commissions.read_all` | admin |
| `payouts.read_all` | admin |
| `payouts.manage` | admin |
| `purchases.refund` | admin |

## Routes

### Earner

`GET /api/commissions/mine` (`commissions.read_own`) answers `data`:
`{ totals: { held, payable, batched, paid, balance }, commissions: [Commission] }`, where each total is the sum of `net_amount` and `balance` = held + payable + batched. A `Commission` is `{ commission_id, purchase_id, kind, earner_role, gross_amount, wht_amount, net_amount, wht_rate, status, hold_until, payout_id, paid_at, date_created }`. Newest first, no paging.

`GET /api/payout-details/mine` (`payout_details.manage_own`) answers `data`: `{ mpesa_phone, kra_pin, verified, payout_hold_until }`, or `null` when none was saved yet.

`PUT /api/payout-details/mine` (`payout_details.manage_own`) body `{ "mpesa_phone": "0712345678", "kra_pin": "A123456789B" }`. The phone must be a Kenyan mobile number (normalised to `+2547...`); the PIN is `A` + 9 digits + a letter, upper-cased, stored encrypted. Answers 200 with `data` `{ number_changed }`. Changing the number clears `verified` and holds payouts for `PAYOUT_NUMBER_CHANGE_HOLD_HOURS`; the old number gets an SMS and the account email an email (hookable sender, nothing logged beyond ids). Changing only the PIN clears `verified` but sets no hold.

### Staff

`GET /api/commissions` (`commissions.read_all`) query `status`, `user_id`, `limit` (default 50, max 200), `offset`; answers `{ commissions: [Commission], count }`.

`GET /api/payout-details` (`payouts.read_all`) query `limit`, `offset`; answers `{ payout_details: [{ usr_id, first_name, last_name, mpesa_phone, kra_pin, verified, payout_hold_until }], count }`.

`POST /api/payout-details/:userId/verify` (`payouts.manage`) marks the details verified. Errors: 404 `payout_details_not_found`, 422 `kra_pin_required`, 422 `mpesa_phone_required`.

`GET /api/payouts/batches` (`payouts.read_all`) query `limit`, `offset`; answers `{ batches: [{ batch_id, friday_date, status, payout_count, held_back_count, total_net, total_gross, total_wht, wht_due_date, note }], count }`.

`GET /api/payouts/batches/:id` (`payouts.read_all`) answers `{ batch, payouts: [{ payout_id, usr_id, first_name, last_name, mpesa_phone, amount, gross_amount, wht_amount, status, mpesa_reference, failure_reason, paid_at }] }`; 404 `batch_not_found`.

`GET /api/payouts/batches/:id/wht-schedule` (`payouts.read_all`) answers `{ schedule: [{ usr_id, kra_pin, gross_amount, wht_amount, net_amount }], wht_due_date }`, the list for the iTax withholding return.

`POST /api/payouts/:id/mark-paid` (`payouts.manage`) body `{ "reference": "SLK1234ABC" }` (3 to 50 characters, unique). Errors: 404 `payout_not_found`, 409 `payout_not_pending`, 409 `reference_taken`.

`POST /api/payouts/:id/mark-failed` (`payouts.manage`) body `{ "reason": "..." }` (1 to 200 characters). Errors: 404 `payout_not_found`, 409 `payout_not_pending`.

`GET /api/payouts/pause` (`payouts.read_all`) answers `{ paused: bool }`. `PUT /api/payouts/pause` (`payouts.manage`) body `{ "paused": true }` answers the same shape.

`POST /api/purchases/:id/refund` (`purchases.refund`) body `{ "reason": "..." }` (1 to 200 characters). The purchase must be `paid`: it becomes `refunded`, its held and payable commission rows become `reversed`, and each batched or paid row gets a negative `clawback` row. No money is sent to the student. Answers `{ reversed, clawbacks }`. Errors: 404 `purchase_not_found`, 409 `purchase_not_paid`. A second refund of the same purchase answers 409 `purchase_not_paid`.

Errors use the `models.APIResponse` envelope with `error` set to the code word above; validation failures answer 422 `validation_failed` with `data.fields`.

## SQL contract (public schema)

Files: `db/schema/public/billing/352-alter_purchase_attribution.sql` and `401-fk_purchase_attribution.sql`; `db/schema/public/commission/` `350-tbl_commission.sql`, `351-tbl_payout_batch.sql`, `352-tbl_payout.sql`, `353-tbl_payout_detail.sql`, `354-tbl_setting.sql`, `400-commission_constraints.sql`, `410-commission_triggers.sql`, `650` onward the procedures and functions below, `850-seed_commission_rate.sql`. Every table ends with `date_created` and `last_updated`. All SQL is additive and idempotent (`IF NOT EXISTS`, `CREATE OR REPLACE`).

Tables:

- `tbl_purchase` gets `referrer_usr_id INTEGER NULL` and `creator_usr_id INTEGER NULL` (foreign keys to `tbl_user`).
- `tbl_commission(commission_id BIGSERIAL PK, purchase_id BIGINT, usr_id INTEGER, earner_role VARCHAR(20) ('instructor','content_creator'), kind VARCHAR(20) ('referral','revenue_share','clawback'), net_amount, gross_amount, wht_amount NUMERIC(12,2), wht_rate NUMERIC(5,2), status VARCHAR(20) ('held','payable','batched','paid','reversed'), hold_until TIMESTAMP NULL, payout_id BIGINT NULL, reverses_commission_id BIGINT NULL, paid_at TIMESTAMP NULL)`. Unique `(purchase_id, kind)` where kind is `referral` or `revenue_share`; unique `reverses_commission_id` where not null. Clawbacks hold negative amounts.
- `tbl_payout_batch(batch_id BIGSERIAL PK, friday_date DATE UNIQUE, status VARCHAR(20) ('open','paused','closed'), payout_count INTEGER, held_back_count INTEGER, total_net, total_gross, total_wht NUMERIC(12,2), wht_due_date DATE, note VARCHAR(200) NULL)`.
- `tbl_payout(payout_id BIGSERIAL PK, batch_id BIGINT, usr_id INTEGER, mpesa_phone VARCHAR(500) (encrypted), amount, gross_amount, wht_amount NUMERIC(12,2), status VARCHAR(20) ('pending','sending','paid','failed'), mpesa_reference VARCHAR(50) NULL (unique where not null), failure_reason VARCHAR(200) NULL, paid_at TIMESTAMP NULL)`.
- `tbl_payout_detail(detail_id SERIAL PK, usr_id INTEGER UNIQUE, mpesa_phone VARCHAR(500) (encrypted), kra_pin VARCHAR(500) (encrypted), verified BOOLEAN DEFAULT false, verified_by INTEGER NULL, verified_at TIMESTAMP NULL, payout_hold_until TIMESTAMP NULL)`.
- `tbl_setting(setting_key VARCHAR(50) PK, setting_value VARCHAR(200))`.

Triggers: a `BEFORE DELETE` trigger on `tbl_commission` and `tbl_payout` raises `P0409`; a `BEFORE UPDATE` trigger raises `P0409` when `OLD.status = 'paid'`.

Procedures (OUT `p_result jsonb`, reasons in the JSON, as the R2 purchase procedures):

- `spo_commission_write_for_purchase(IN p_purchase_id BIGINT)`: no-op unless the purchase is `paid`; writes the referral and revenue-share rows with `ON CONFLICT DO NOTHING`. Called from `spo_purchase_mark_paid` (same signature, replaced with `CREATE OR REPLACE`).
- `spo_commission_sweep(OUT p_released INTEGER)`.
- `spo_purchase_refund(IN p_purchase_id BIGINT, IN p_reason VARCHAR, IN p_actor_id INTEGER, OUT p_result jsonb)`: `{ok, reason ('not_found'|'not_paid'), reversed, clawbacks}`.
- `spo_payout_detail_save(IN p_usr_id INTEGER, IN p_mpesa_phone VARCHAR, IN p_kra_pin VARCHAR, IN p_hold_hours INTEGER, OUT p_result jsonb)`: `{ok, number_changed, previous_mpesa_phone}`.
- `spo_payout_detail_verify(IN p_usr_id INTEGER, IN p_actor_id INTEGER, OUT p_result jsonb)`: `{ok, reason ('not_found'|'kra_pin_required'|'mpesa_phone_required')}`.
- `spo_payout_batch_build(IN p_friday_date DATE, IN p_min_amount NUMERIC, IN p_cap_amount NUMERIC, IN p_spike_sales INTEGER, OUT p_result jsonb)`: `{status ('created'|'exists'|'paused_switch'|'paused_cap'|'nothing'), batch_id, payout_count, held_back_count, total_net, total_gross, total_wht}`.
- `spo_payout_mark_paid(IN p_payout_id BIGINT, IN p_reference VARCHAR, IN p_actor_id INTEGER, OUT p_result jsonb)`: `{ok, reason ('not_found'|'not_pending'|'reference_taken')}`.
- `spo_payout_mark_failed(IN p_payout_id BIGINT, IN p_reason VARCHAR, IN p_actor_id INTEGER, OUT p_result jsonb)`: `{ok, reason ('not_found'|'not_pending')}`.
- `spo_setting_set(IN p_key VARCHAR, IN p_value VARCHAR, IN p_actor_id INTEGER)`.

Functions (return `jsonb`; the encrypted names `mpesa_phone`, `kra_pin` and `previous_mpesa_phone` are decrypted by the db layer): `fnc_get_setting(p_key) -> varchar`, `fnc_get_my_commissions(p_usr_id)`, `fnc_get_commissions(p_status, p_usr_id, p_limit, p_offset)`, `fnc_get_payout_detail(p_usr_id)`, `fnc_list_payout_details(p_limit, p_offset)`, `fnc_get_payout_batches(p_limit, p_offset)`, `fnc_get_payout_batch(p_batch_id)`, `fnc_get_payout_wht_schedule(p_batch_id)`. A null filter means no filter; the list functions return `{ "<list>": [...], "count": n }` where count is the total before paging.

Every write procedure calls `spo_audit_log_write` with ids only: `commission_write`, `commission_sweep`, `purchase_refund`, `payout_detail_save`, `payout_detail_verify`, `payout_batch_build`, `payout_mark_paid`, `payout_mark_failed`, `payout_pause`.

## Go contract

- `models/commission.go`, `models/payout.go`: the structs above, snake_case tags.
- `services/commission_service.go`: `GetMyCommissions(ctx, userID)`, `GetCommissions(ctx, filters)`, `RefundPurchase(ctx, purchaseID, actorID, reason)`, `RunCommissionSweep(ctx) (released int, err error)`.
- `services/payout_service.go`: `GetMyPayoutDetails`, `SavePayoutDetails` (sends the number-change notice), `ListPayoutDetails`, `VerifyPayoutDetails`, `ListPayoutBatches`, `GetPayoutBatch`, `GetPayoutWHTSchedule`, `MarkPayoutPaid`, `MarkPayoutFailed`, `GetPayoutsPaused`, `SetPayoutsPaused`, `BuildPayoutBatch(ctx, fridayDate)` (reads the env keys, sends the cap alert and the Friday summary).
- `services/commission_errors.go`: typed errors mapped in one `RespondCommissionError`, same style as `purchase_errors.go`.
- `services/commission_jobs.go`: `StartCommissionSweep(ctx)`, `StartPayoutBatch(ctx)`, `SetPayoutAlertSender(fn) (restore func())`.
- Controllers `commission_controller.go`, `payout_controller.go`; routes `routes/commission_routes.go` (`RegisterCommissionRoutes`) and the refund route in `routes/purchase_routes.go`.

## Payout schedule (configurable period)

The batch no longer runs only on Fridays. An admin sets the schedule on `/admin/payouts`; it is stored in `tbl_setting` and read by the job every run, so a change applies from the next run with no restart. Past batches are never changed, and rows that are not due simply wait for the next batch. `tbl_payout_batch.friday_date` keeps its name and now means the **run date** of the batch (the API field `friday_date` likewise); `PAYOUT_WEEKLY_CAP_KES` keeps its name and is the cap **per batch**.

Settings (seeded with the old behaviour):

| Key | Values | Default |
|---|---|---|
| `payout_period` | `weekly`, `fortnightly`, `monthly` | `weekly` |
| `payout_weekday` | 1 to 7 (Monday to Sunday), used by weekly and fortnightly | 5 (Friday) |
| `payout_month_day` | 1 to 28, used by monthly | 1 |

The hour stays the env key `PAYOUT_BATCH_HOUR` (Nairobi time).

Next run date, computed in SQL from a given date `p_today` (the Nairobi date): the first date `D >= p_today` for which no batch exists, and which matches the period: weekly, the weekday of `D` is `payout_weekday`; fortnightly, the same and `D` is at least 14 days after the latest existing batch date (no latest batch means no extra condition); monthly, the day of the month of `D` is `payout_month_day`. The job builds a batch only when `next_run_date` equals today in Nairobi and the hour is reached; a day missed while the server was down is not caught up (as before). The one-batch-per-date rule of `spo_payout_batch_build` still stops duplicates.

### Routes

`GET /api/payouts/schedule` (`payouts.read_all`) answers `{ period, weekday, month_day, hour, next_run_date }` (`next_run_date` as `YYYY-MM-DD`, `hour` from the env key).

`PUT /api/payouts/schedule` (`payouts.manage`) body `{ "period": "fortnightly", "weekday": 5, "month_day": 1 }`. `period` is required. `weekday` is required when the period is `weekly` or `fortnightly`, `month_day` when it is `monthly`; the other value may be left out and then stays as stored. Answers the same shape as GET. Errors: 422 `period_invalid`, 422 `weekday_invalid`, 422 `month_day_invalid`, 400 for a malformed body.

### SQL

- `db/schema/public/commission/852-seed_payout_schedule.sql`: the three settings rows, idempotent (`ON CONFLICT DO NOTHING`).
- `667-fnc_get_payout_schedule.sql`: `fnc_get_payout_schedule(p_today DATE) RETURNS jsonb` = `{period, weekday, month_day, next_run_date}`; missing rows fall back to the defaults.
- `668-spo_payout_schedule_set.sql`: `spo_payout_schedule_set(IN p_period VARCHAR, IN p_weekday INTEGER, IN p_month_day INTEGER, IN p_actor_id INTEGER, OUT p_result jsonb)` -> `{ok: true}` or `{ok: false, reason: 'period_invalid'|'weekday_invalid'|'month_day_invalid'}`; NULL weekday or month day keeps the stored value; writes the settings and one audit row `payout_schedule_set` (ids and values only).

### Go

`models.PayoutSchedule`, `models.PayoutScheduleRequest`; `services.GetPayoutSchedule(ctx)`, `services.SetPayoutSchedule(ctx, actorID, req)`; the job uses `fnc_get_payout_schedule` for the due check.
