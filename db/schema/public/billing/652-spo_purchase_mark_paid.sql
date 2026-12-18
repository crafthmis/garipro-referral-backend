-- Marks a pending purchase paid once its M-Pesa payment is confirmed. Idempotent: only pending becomes paid;
-- a paid, failed or refunded purchase, or an unknown id, is left alone without an error.
-- vat_amount = round(amount * vat_rate / (100 + vat_rate), 2) with the vat_rate in force that day;
-- net_amount = amount - vat_amount (1000.00 at 16 gives net 862.07 and vat 137.93).
-- R4: when the purchase just became paid, its commission rows are written in the same transaction
-- (spo_commission_write_for_purchase); a repeat call changes nothing and writes nothing.
CREATE OR REPLACE PROCEDURE public.spo_purchase_mark_paid(
    IN p_purchase_id BIGINT,
    IN p_mpesa_payment_id BIGINT
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_rate NUMERIC := COALESCE(public.fnc_get_rate('vat_rate', CURRENT_DATE), 0);
    v_rows INTEGER;
BEGIN
    UPDATE public.tbl_purchase
       SET status = 'paid',
           mpesa_payment_id = p_mpesa_payment_id,
           paid_at = LOCALTIMESTAMP,
           vat_amount = round(amount * v_rate / (100 + v_rate), 2),
           net_amount = amount - round(amount * v_rate / (100 + v_rate), 2),
           last_updated = CURRENT_TIMESTAMP
     WHERE purchase_id = p_purchase_id AND status = 'pending';
    GET DIAGNOSTICS v_rows = ROW_COUNT;

    IF v_rows > 0 THEN
        CALL public.spo_commission_write_for_purchase(p_purchase_id);
    END IF;
END;
$$;
