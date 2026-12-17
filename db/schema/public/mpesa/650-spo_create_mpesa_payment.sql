-- Procedure: public.spo_create_mpesa_payment
-- Inserts a pending payment under a temporary reference, before the gateway is called.
-- p_phone is encrypted by the db layer. A blank purpose is stored as 'generic'.

CREATE OR REPLACE PROCEDURE public.spo_create_mpesa_payment(
    p_checkout_request_id VARCHAR(100),
    p_user_id             BIGINT,
    p_phone               VARCHAR(200),
    p_amount_kes          NUMERIC(10,2),
    p_purchase_id         BIGINT      DEFAULT NULL,
    p_purpose             VARCHAR(50) DEFAULT NULL
)
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO public.tbl_mpesa_payment (
        checkout_request_id, user_id, phone_number, amount_kes, purchase_id, purpose,
        status, initiated_at, date_created, last_updated
    ) VALUES (
        p_checkout_request_id, p_user_id, p_phone, p_amount_kes, p_purchase_id,
        COALESCE(NULLIF(btrim(p_purpose), ''), 'generic'),
        'pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
    );
END;
$$;
