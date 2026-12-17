# Payments (M-Pesa through the gateway)

The payment is synchronous. `POST /api/payments/mpesa/initiate` saves a pending row, asks the gateway for an STK
prompt and waits for the customer. Outcomes: 200 paid and delivered, 202 paid and delivery pending (the reconciler
finishes it), 402 `payment_cancelled` / `payment_failed`, 409 `payment_in_progress`, 502 `gateway_unavailable` /
`gateway_timeout` / `payment_unconfirmed`. The gateway reply is read by exact key (`status` "00" plus a receipt is
paid; capital `Status` 1032 is cancelled); the nested `merchantMsg.status` is never trusted.

A payment points at what it buys with `purchase_id` (nullable, no FK yet) and `purpose` (for example
`course_category`). The purchase module registers `services.SetPaymentFulfilmentHook` to deliver a completed
payment (must be idempotent); with no hook a completed payment is marked fulfilled at once.

Schema: `db/schema/public/mpesa/` (350 tables, 650+ functions). Receipts are unique (`uq_mpesa_payment_receipt`),
completion only changes a `pending` row, and `spo_mark_mpesa_payment_fulfilled` is idempotent.

Background jobs (start from main): `services.StartMpesaReconciler(ctx)` and `services.StartMpesaStuckWatch(ctx)`;
register the alert mailer with `services.SetStuckAlertSender`.

## Environment variables (names and defaults only)

| Name | Default | Meaning |
|---|---|---|
| `MPESA_GATEWAY_URL` | the live gateway address | Gateway endpoint; in development point it at a local mock |
| `MPESA_GATEWAY_TIMEOUT_SECONDS` | 90 | How long the call waits for the customer |
| `MPESA_TILL_NUMBER` | none, required | Receiving till, sent as `shortCode` |
| `MPESA_SHORTCODE` | none, required | Our business short code, sent as `businessShortCode` |
| `MPESA_ALLOW_REAL_GATEWAY` | false | Outside `GO_ENV=production` the live gateway host is refused unless this is `true` |
| `GO_ENV` | production | `production` lifts the real-gateway guard |
| `MPESA_DUPLICATE_WINDOW_SECONDS` | 120 | A pending payment this young blocks a second prompt by the same user |
| `MPESA_RECONCILE_GRACE_SECONDS` | 30 | A completed, undelivered payment must sit this long before it is repaired |
| `MPESA_RECONCILE_INTERVAL_SECONDS` | 60 | Reconciler period |
| `MPESA_RECONCILE_BATCH_LIMIT` | 50 | Payments repaired per pass |
| `MPESA_STUCK_AFTER_SECONDS` | 900 | Pending or undelivered longer than this is stuck |
| `MPESA_STUCK_WATCH_INTERVAL_SECONDS` | 300 (minimum 60) | Stuck watcher period |
| `PLATFORM_ALERT_EMAIL` | empty | Alert address; empty means log only, nothing recorded |
| `ENCRYPTION_KEY`, `ENCRYPTION_IV` | none, required | The phone number is stored encrypted by the db layer |
