-- Procedure: public.spo_set_mpesa_gateway_result
-- Records the gateway's answer on a payment row found by the reference it was created with (or, on a repeat
-- call, by the gateway checkout id it already carries).
--   * checkout_request_id is swapped for the gateway's id when supplied; the original stays in initial_reference.
--   * A NULL parameter leaves the column as it is (NULL status keeps the current status).
--   * IDEMPOTENT: a payment that is already completed, failed or cancelled keeps its status and receipt; only a
--     'pending' row can change status. A repeat of the same completion is a no-op.
--   * RECEIPT UNIQUENESS: the unique index uq_mpesa_payment_receipt refuses a receipt already on another row
--     (unique_violation 23505); Go leaves such a payment pending for a person.

CREATE OR REPLACE PROCEDURE public.spo_set_mpesa_gateway_result(
    p_reference            VARCHAR(100),
    p_checkout_request_id  VARCHAR(100) DEFAULT NULL,
    p_merchant_request_id  VARCHAR(100) DEFAULT NULL,
    p_status               VARCHAR(20)  DEFAULT NULL,
    p_mpesa_receipt_number VARCHAR(50)  DEFAULT NULL,
    p_gateway_message      TEXT         DEFAULT NULL,
    p_payload              JSONB        DEFAULT NULL
)
LANGUAGE plpgsql
AS $$
BEGIN
    UPDATE public.tbl_mpesa_payment
    SET
        initial_reference    = COALESCE(initial_reference, checkout_request_id),
        checkout_request_id  = COALESCE(NULLIF(p_checkout_request_id, ''), checkout_request_id),
        merchant_request_id  = COALESCE(NULLIF(p_merchant_request_id, ''), merchant_request_id),
        status               = CASE WHEN status = 'pending' THEN COALESCE(p_status, status) ELSE status END,
        mpesa_receipt_number = CASE WHEN status = 'pending'
                                    THEN COALESCE(NULLIF(upper(btrim(p_mpesa_receipt_number)), ''), mpesa_receipt_number)
                                    ELSE mpesa_receipt_number END,
        gateway_message      = CASE WHEN status = 'pending' THEN COALESCE(p_gateway_message, gateway_message) ELSE gateway_message END,
        callback_payload     = COALESCE(p_payload, callback_payload),
        completed_at         = CASE
                                   WHEN status = 'pending' AND p_status IN ('completed', 'failed', 'cancelled')
                                   THEN CURRENT_TIMESTAMP ELSE completed_at END,
        last_updated         = CURRENT_TIMESTAMP
    WHERE checkout_request_id = p_reference
       OR initial_reference   = p_reference;
END;
$$;
