-- Rates and settings with a start date (R2). rate_key: student_price (KES, VAT included), vat_rate (percent).
-- The value in force on a day is the row with the latest effective_from on or before that day (fnc_get_rate).
CREATE TABLE IF NOT EXISTS public.tbl_rate (
    rate_id         SERIAL PRIMARY KEY,
    rate_key        VARCHAR(50)   NOT NULL,
    amount          NUMERIC(12,2) NOT NULL,
    effective_from  DATE          NOT NULL,
    date_created    TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated    TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_rate_key_from UNIQUE (rate_key, effective_from),
    CONSTRAINT chk_rate_amount CHECK (amount >= 0)
);
