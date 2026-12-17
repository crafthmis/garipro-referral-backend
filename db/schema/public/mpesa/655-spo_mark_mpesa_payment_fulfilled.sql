-- Procedure: public.spo_mark_mpesa_payment_fulfilled
-- Marks a COMPLETED payment as delivered. Idempotent: the first call stamps fulfilled_at, later calls change nothing.
-- OUT out_marked is TRUE only when this call did the marking.

CREATE OR REPLACE PROCEDURE public.spo_mark_mpesa_payment_fulfilled(
    p_payment_id    BIGINT,
    OUT out_marked  BOOLEAN
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_id BIGINT;
BEGIN
    UPDATE public.tbl_mpesa_payment
    SET fulfilled_at = CURRENT_TIMESTAMP, last_updated = CURRENT_TIMESTAMP
    WHERE payment_id = p_payment_id
      AND status = 'completed'
      AND fulfilled_at IS NULL
    RETURNING payment_id INTO v_id;
    out_marked := v_id IS NOT NULL;
END;
$$;
