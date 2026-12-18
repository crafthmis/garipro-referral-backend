-- One commission row per earner and purchase (R4). Rows are never deleted and a paid row is never changed (410 triggers).
-- kind: referral (instructor), revenue_share (content creator), clawback (negative, written on a refund after batching).
-- status: held, payable, batched, paid, reversed. net is what the earner receives; gross = net + wht.
CREATE TABLE IF NOT EXISTS public.tbl_commission (
    commission_id           BIGSERIAL PRIMARY KEY,
    purchase_id             BIGINT        NOT NULL,
    usr_id                  INTEGER       NOT NULL,
    earner_role             VARCHAR(20)   NOT NULL,
    kind                    VARCHAR(20)   NOT NULL,
    net_amount              NUMERIC(12,2) NOT NULL,
    gross_amount            NUMERIC(12,2) NOT NULL,
    wht_amount              NUMERIC(12,2) NOT NULL,
    wht_rate                NUMERIC(5,2)  NOT NULL,
    status                  VARCHAR(20)   NOT NULL DEFAULT 'held',
    hold_until              TIMESTAMP WITHOUT TIME ZONE NULL,
    payout_id               BIGINT        NULL,
    reverses_commission_id  BIGINT        NULL,
    paid_at                 TIMESTAMP WITHOUT TIME ZONE NULL,
    date_created            TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated            TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
