-- One payout per earner and batch (R4). mpesa_phone is encrypted by the db layer and copied from tbl_payout_detail.
-- Rows are never deleted and a paid row is never changed (410 triggers).
CREATE TABLE IF NOT EXISTS public.tbl_payout (
    payout_id        BIGSERIAL PRIMARY KEY,
    batch_id         BIGINT        NOT NULL,
    usr_id           INTEGER       NOT NULL,
    mpesa_phone      VARCHAR(500)  NOT NULL,
    amount           NUMERIC(12,2) NOT NULL,
    gross_amount     NUMERIC(12,2) NOT NULL,
    wht_amount       NUMERIC(12,2) NOT NULL,
    status           VARCHAR(20)   NOT NULL DEFAULT 'pending',
    mpesa_reference  VARCHAR(50)   NULL,
    failure_reason   VARCHAR(200)  NULL,
    paid_at          TIMESTAMP WITHOUT TIME ZONE NULL,
    date_created     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
