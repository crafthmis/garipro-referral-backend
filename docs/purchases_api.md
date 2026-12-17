# Student purchases API contract (R2: student sign-up and licence category purchases, 2026-12-17)

Single source of truth shared by the backend and the frontend. All answers use the `APIResponse` envelope `{success, data, error, message}`. JSON keys are snake_case. Errors: `error` is the code word, `data.code` repeats it for the purchase and sign-up errors, validation errors are 422 `validation_failed` with `data.fields = [{field, message}]`. Unauthenticated 401, no permission 403 `{error:"Insufficient permissions", required_permission}`, disabled account 401 `account_disabled`. The M-Pesa payment itself works as described in `docs/payments.md`.

## Permissions
- student: `purchases.create` (buy a category), `purchases.read_own` (list own purchases)
- admin: `purchases.read_all` (list every purchase)

## Licence categories
`category_code` is always lower case: `a`, `a_taxi`, `b1`, `b2`, `c` (labels `Class A`, `Class A taxi`, `Class B1`, `Class B2`, `Class C`). They are the enabled values of the `licence_categories` list of values; the code is lower case because `chk_core_lov_code` allows only `[a-z0-9_]`. The server lower-cases and trims the code it receives, then the database accepts only an enabled code; anything else is 422 `category_invalid`. The database itself compares exactly, so a procedure call with `B1` is `category_invalid` too.

## Price, net and VAT
- The price comes from the database (`tbl_rate`, key `student_price`, KES 1000.00 per category, VAT included), never from the client. The amount charged is that price at the moment the purchase is started.
- Net and VAT are fixed when the payment is confirmed (`spo_purchase_mark_paid`), from the `vat_rate` in force that day (16): `vat_amount = round(amount * vat_rate / (100 + vat_rate), 2)` and `net_amount = amount - vat_amount`. A 1000.00 purchase gives net 862.07 and VAT 137.93. While a purchase is not paid, `net_amount` and `vat_amount` are `null`.

## Status
`pending` (started, payment not confirmed yet), `paid` (payment confirmed; net and VAT fixed, `paid_at` set), `failed` (payment declined, cancelled, failed or never charged), `refunded` (reserved: no endpoint sets it in R2).
A student has at most one `pending` or `paid` purchase per category. A `failed` purchase does not count: the student can start the category again, which creates a new purchase row and leaves the failed one in the history.

## Sign-up (public)
- `POST /api/students/register` (no JWT) body `{first_name, last_name, email, phone}`, all required. Creates an enabled user with the role `student`. 201 `{success:true, message}` with no `data` and no token: nobody is signed in; the student signs in with the one-time code as usual (`/api/auth/otp/send`, `/api/auth/otp/verify`).
  Errors: 400 invalid body (not JSON or a field missing); 422 `validation_failed` (`data.fields`: name, email or phone not valid); 409 `account_exists` (the email or the phone already belongs to an account; the answer does not say which); 429 `rate_limited`.
  Rate limit: one client address may make 20 of these requests a minute by default (fixed window from its first request); the limit and the window are the settings `RATE_LIMIT_STUDENT_REGISTER_MAX` (20) and `RATE_LIMIT_STUDENT_REGISTER_WINDOW_SECONDS` (60), read when the server starts. A missing, non-numeric or non-positive value uses the default. The next one answers 429 `rate_limited` with a `Retry-After` header (seconds) and `data.retry_after_seconds`. Same limiter and same `TRUSTED_PROXIES` rule as the referral link check (see `docs/instructor_api.md`); counters are in memory and per instance.

## Purchases (JWT; permission in brackets)
- `POST /api/purchases` [purchases.create] body `{category_code, phone}`. `category_code` is required (400 without it). `phone` is required, there is no fallback to the phone of the account: it is the number that receives the M-Pesa prompt; without it the answer is 422 `validation_failed` with `data.fields = [{field:"phone", message}]`. No amount is accepted.
  The call is synchronous: it creates the pending purchase, sends the STK prompt and waits until the student pays, cancels or the gateway times out.
  - 201 `{purchase_id, amount, payment: {status, message, checkout_request_id, payment_id, amount_kes, purchase_id, purpose}}`. `payment.status` is `completed` (paid and the purchase is marked paid) or `processing` (paid; delivery is being finished by the reconciler, the purchase turns `paid` shortly).
  - 402 `payment_cancelled` (the student cancelled) or `payment_failed` (the gateway reported a failure). The purchase is marked `failed`; the student may try again.
  - 409 `already_purchased` (a pending or paid purchase of that category exists); 409 `payment_in_progress` (an earlier prompt of this user is still unresolved; the purchase just created is marked `failed`); 409 `price_missing` (no student price is set).
  - 422 `category_invalid`; 422 `validation_failed` (phone missing).
  - 502 `gateway_unavailable` (nothing was sent; the purchase is marked `failed`, retry is possible), 502 `gateway_timeout` or `payment_unconfirmed` (the charge may still happen). In the last two the purchase stays `pending`, so a second start of the same category is 409 `already_purchased`; the fulfilment hook finishes it when the payment is completed (reconciler or a staff settlement, `POST /api/payments/mpesa/:paymentId/resolve`).
- `GET /api/purchases/mine` [purchases.read_own] -> `{purchases: [Purchase], count}` the signed-in student's own purchases, newest first, no paging.
- `GET /api/purchases?status=&category_code=&limit=&offset=` [purchases.read_all] -> `{purchases: [Purchase], count}` every purchase, newest first. Empty filters mean none; `limit` 0 or absent means no limit; a negative `limit` or `offset` is 400. `count` is the number of rows returned, not a total.

Purchase object (13 keys): `{purchase_id, user_id, student_name, category_code, category_label, amount, net_amount|null, vat_amount|null, status, mpesa_payment_id|null, mpesa_receipt_number|null, paid_at|null, date_created}`. Timestamps are `YYYY-MM-DDTHH:MM:SSZ`; `category_label` falls back to the code when the list value is gone; the receipt is the M-Pesa receipt of the payment.

## Fulfilment
`services.RegisterPurchaseFulfilmentHook` (registered from `cmd/server/main.go`) is the delivery hook of the payment flow: a completed `course_category` payment marks its purchase paid (`spo_purchase_mark_paid`), a failed or cancelled one marks it failed (`spo_purchase_mark_failed`). Both procedures are idempotent: only a `pending` purchase changes, and running the hook again leaves a paid purchase untouched.

## Not in R2
Refunds (the `refunded` status exists but nothing sets it; they come with the R4 ledger), instalments (R2b), invites (R3), access to course content after payment, the commission ledger and payouts (R4), and the frontend (student catalogue and pay page).
