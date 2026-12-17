-- Table: public.tbl_mpesa_stuck_alert
-- One row per stuck payment already alerted, so the watcher alerts each payment ONCE.
--   kind    payment_pending (pending past the threshold) | payment_unfulfilled (paid, not delivered)

CREATE TABLE IF NOT EXISTS public.tbl_mpesa_stuck_alert (
    alert_id      BIGSERIAL    PRIMARY KEY,
    kind          VARCHAR(30)  NOT NULL,
    ref_id        BIGINT       NOT NULL,
    alerted_at    TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_mpesa_stuck_alert_kind CHECK (kind IN ('payment_pending', 'payment_unfulfilled')),
    CONSTRAINT uq_mpesa_stuck_alert UNIQUE (kind, ref_id)
);
