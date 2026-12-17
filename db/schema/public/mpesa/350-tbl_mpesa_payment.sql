-- Table: public.tbl_mpesa_payment
-- One row per M-Pesa STK prompt, charged synchronously through the payment gateway.
-- The row is saved BEFORE the gateway call under a temporary reference (checkout_request_id = 'GW-...'),
-- then given the gateway's own ids. purchase_id / purpose link the payment to what it pays for
-- (purpose e.g. 'course_category'); purchase_id has no FK yet, the purchase table links later.
--   fulfilled_at  set once whatever the payment buys has been delivered (idempotent, see spo_mark_mpesa_payment_fulfilled)

CREATE TABLE IF NOT EXISTS public.tbl_mpesa_payment (
    payment_id            BIGSERIAL      PRIMARY KEY,
    checkout_request_id   VARCHAR(100)   NOT NULL UNIQUE,
    initial_reference     VARCHAR(100),
    merchant_request_id   VARCHAR(100),
    user_id               BIGINT         NOT NULL,
    phone_number          VARCHAR(200)   NOT NULL,
    purchase_id           BIGINT,
    purpose               VARCHAR(50)    NOT NULL DEFAULT 'generic',
    amount_kes            NUMERIC(10,2)  NOT NULL,
    status                VARCHAR(20)    NOT NULL DEFAULT 'pending',
    mpesa_receipt_number  VARCHAR(50),
    gateway_message       TEXT,
    callback_payload      JSONB,
    initiated_at          TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at          TIMESTAMP WITHOUT TIME ZONE,
    fulfilled_at          TIMESTAMP WITHOUT TIME ZONE,
    date_created          TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated          TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_mpesa_status CHECK (status IN ('pending', 'completed', 'failed', 'cancelled')),
    CONSTRAINT chk_mpesa_amount CHECK (amount_kes > 0)
);

-- One row per M-Pesa receipt (case-insensitive).
CREATE UNIQUE INDEX IF NOT EXISTS uq_mpesa_payment_receipt
    ON public.tbl_mpesa_payment (upper(mpesa_receipt_number))
    WHERE mpesa_receipt_number IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_mpesa_payment_user ON public.tbl_mpesa_payment (user_id);
CREATE INDEX IF NOT EXISTS idx_mpesa_payment_status ON public.tbl_mpesa_payment (status);
CREATE INDEX IF NOT EXISTS idx_mpesa_payment_initiated ON public.tbl_mpesa_payment (initiated_at);
CREATE INDEX IF NOT EXISTS idx_mpesa_payment_initial_reference ON public.tbl_mpesa_payment (initial_reference);
CREATE INDEX IF NOT EXISTS idx_mpesa_payment_purchase ON public.tbl_mpesa_payment (purchase_id) WHERE purchase_id IS NOT NULL;

COMMENT ON TABLE public.tbl_mpesa_payment IS 'M-Pesa STK payments taken through the payment gateway. One row per prompt.';
COMMENT ON COLUMN public.tbl_mpesa_payment.purchase_id IS 'Generic reference to what is bought (no FK yet).';
COMMENT ON COLUMN public.tbl_mpesa_payment.purpose IS 'What kind of purchase purchase_id refers to, e.g. course_category.';
COMMENT ON COLUMN public.tbl_mpesa_payment.phone_number IS 'Stored encrypted (p_phone is encrypted by the db layer).';
