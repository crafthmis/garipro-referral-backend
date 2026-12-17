-- A student's purchase of one licence category (R2). net_amount and vat_amount are fixed when the payment is
-- confirmed (spo_purchase_mark_paid). One pending or paid purchase per student and category.
CREATE TABLE IF NOT EXISTS public.tbl_purchase (
    purchase_id        BIGSERIAL PRIMARY KEY,
    user_id            INTEGER       NOT NULL,
    category_code      VARCHAR(20)   NOT NULL,
    amount             NUMERIC(12,2) NOT NULL,
    net_amount         NUMERIC(12,2) NULL,
    vat_amount         NUMERIC(12,2) NULL,
    status             VARCHAR(20)   NOT NULL DEFAULT 'pending',
    mpesa_payment_id   BIGINT        NULL,
    paid_at            TIMESTAMP WITHOUT TIME ZONE NULL,
    date_created       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT chk_purchase_status CHECK (status IN ('pending', 'paid', 'failed', 'refunded')),
    CONSTRAINT chk_purchase_amount CHECK (amount > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_purchase_user_category_open
    ON public.tbl_purchase (user_id, category_code) WHERE status IN ('pending', 'paid');
CREATE INDEX IF NOT EXISTS idx_purchase_user ON public.tbl_purchase (user_id);
CREATE INDEX IF NOT EXISTS idx_purchase_status ON public.tbl_purchase (status);
