-- One Friday payout batch per friday_date (R4). status: open, paused (cap exceeded), closed.
CREATE TABLE IF NOT EXISTS public.tbl_payout_batch (
    batch_id         BIGSERIAL PRIMARY KEY,
    friday_date      DATE          NOT NULL,
    status           VARCHAR(20)   NOT NULL DEFAULT 'open',
    payout_count     INTEGER       NOT NULL DEFAULT 0,
    held_back_count  INTEGER       NOT NULL DEFAULT 0,
    total_net        NUMERIC(12,2) NOT NULL DEFAULT 0,
    total_gross      NUMERIC(12,2) NOT NULL DEFAULT 0,
    total_wht        NUMERIC(12,2) NOT NULL DEFAULT 0,
    wht_due_date     DATE          NULL,
    note             VARCHAR(200)  NULL,
    date_created     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
