-- The daily sweep: held rows whose hold_until has passed and whose purchase is still paid become payable.
-- p_released is the number of rows moved. Audit action commission_sweep only when something moved.
CREATE OR REPLACE PROCEDURE public.spo_commission_sweep(OUT p_released INTEGER)
LANGUAGE plpgsql
AS $$
BEGIN
    UPDATE public.tbl_commission c
       SET status = 'payable', last_updated = CURRENT_TIMESTAMP
      FROM public.tbl_purchase p
     WHERE c.status = 'held'
       AND c.hold_until <= LOCALTIMESTAMP
       AND p.purchase_id = c.purchase_id
       AND p.status = 'paid';
    GET DIAGNOSTICS p_released = ROW_COUNT;

    IF p_released > 0 THEN
        CALL public.spo_audit_log_write('commission_sweep', NULL, 'commission', NULL,
            jsonb_build_object('released', p_released));
    END IF;
END;
$$;
