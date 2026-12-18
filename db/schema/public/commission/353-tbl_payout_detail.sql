-- An earner's payout details (R4). mpesa_phone and kra_pin are encrypted by the db layer.
-- Changing the number or the PIN clears verified; a number change also sets payout_hold_until.
CREATE TABLE IF NOT EXISTS public.tbl_payout_detail (
    detail_id          SERIAL PRIMARY KEY,
    usr_id             INTEGER       NOT NULL,
    mpesa_phone        VARCHAR(500)  NULL,
    kra_pin            VARCHAR(500)  NULL,
    verified           BOOLEAN       NOT NULL DEFAULT false,
    verified_by        INTEGER       NULL,
    verified_at        TIMESTAMP WITHOUT TIME ZONE NULL,
    payout_hold_until  TIMESTAMP WITHOUT TIME ZONE NULL,
    date_created       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
