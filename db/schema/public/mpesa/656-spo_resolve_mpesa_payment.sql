-- Procedure: public.spo_resolve_mpesa_payment
-- Settles a payment stuck 'pending' (the gateway never answered; there is no status lookup). Admin only (the route gate).
--   p_action 'dismiss'  nothing was charged: status 'cancelled' ("Dismissed by staff").
--   p_action 'resolve'  the customer paid: the receipt is stored, status 'completed' ("Resolved by staff"); the
--                       reconciler then delivers the purchase.
-- Errors: P0404 payment_not_found; P0409 payment_not_pending (HINT = status); P0409 receipt_taken;
--         22023 invalid_receipt (6-20 letters/digits) / invalid_action. The row is locked FOR UPDATE.

CREATE OR REPLACE PROCEDURE public.spo_resolve_mpesa_payment(
    p_payment_id BIGINT,
    p_action     VARCHAR(20),
    p_receipt    VARCHAR(50) DEFAULT NULL,
    p_actor_id   BIGINT      DEFAULT NULL
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_status  VARCHAR(20);
    v_receipt VARCHAR(50);
BEGIN
    IF p_action IS NULL OR p_action NOT IN ('resolve', 'dismiss') THEN
        RAISE EXCEPTION 'invalid_action' USING ERRCODE = '22023';
    END IF;

    SELECT status INTO v_status FROM public.tbl_mpesa_payment WHERE payment_id = p_payment_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'payment_not_found' USING ERRCODE = 'P0404';
    END IF;
    IF v_status <> 'pending' THEN
        RAISE EXCEPTION 'payment_not_pending' USING ERRCODE = 'P0409', HINT = v_status;
    END IF;

    IF p_action = 'dismiss' THEN
        UPDATE public.tbl_mpesa_payment
        SET status = 'cancelled', gateway_message = 'Dismissed by staff',
            completed_at = CURRENT_TIMESTAMP, last_updated = CURRENT_TIMESTAMP
        WHERE payment_id = p_payment_id;
        RETURN;
    END IF;

    v_receipt := upper(btrim(COALESCE(p_receipt, '')));
    IF v_receipt !~ '^[A-Z0-9]{6,20}$' THEN
        RAISE EXCEPTION 'invalid_receipt' USING ERRCODE = '22023';
    END IF;
    IF EXISTS (
        SELECT 1 FROM public.tbl_mpesa_payment
        WHERE upper(mpesa_receipt_number) = v_receipt AND payment_id <> p_payment_id
    ) THEN
        RAISE EXCEPTION 'receipt_taken' USING ERRCODE = 'P0409';
    END IF;

    UPDATE public.tbl_mpesa_payment
    SET status = 'completed', mpesa_receipt_number = v_receipt, gateway_message = 'Resolved by staff',
        completed_at = CURRENT_TIMESTAMP, last_updated = CURRENT_TIMESTAMP
    WHERE payment_id = p_payment_id;
END;
$$;
