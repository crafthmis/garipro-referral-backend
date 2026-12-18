-- Marks a pending payout paid with its M-Pesa reference: its commission rows become paid, and the batch closes when
-- no payout of it is pending or sending.
-- p_result = {"ok": bool, "reason": "not_found"|"not_pending"|"reference_taken" (when not ok)}.
CREATE OR REPLACE PROCEDURE public.spo_payout_mark_paid(
    IN p_payout_id BIGINT,
    IN p_reference VARCHAR,
    IN p_actor_id INTEGER,
    OUT p_result jsonb
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_po public.tbl_payout%ROWTYPE;
BEGIN
    SELECT * INTO v_po FROM public.tbl_payout WHERE payout_id = p_payout_id FOR UPDATE;
    IF NOT FOUND THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'not_found');
        RETURN;
    END IF;
    IF v_po.status <> 'pending' THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'not_pending');
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM public.tbl_payout WHERE mpesa_reference = p_reference) THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'reference_taken');
        RETURN;
    END IF;

    BEGIN
        UPDATE public.tbl_payout
           SET status = 'paid', mpesa_reference = p_reference, paid_at = LOCALTIMESTAMP, last_updated = CURRENT_TIMESTAMP
         WHERE payout_id = p_payout_id;
    EXCEPTION WHEN unique_violation THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'reference_taken');
        RETURN;
    END;

    UPDATE public.tbl_commission
       SET status = 'paid', paid_at = LOCALTIMESTAMP, last_updated = CURRENT_TIMESTAMP
     WHERE payout_id = p_payout_id AND status = 'batched';

    UPDATE public.tbl_payout_batch b
       SET status = 'closed', last_updated = CURRENT_TIMESTAMP
     WHERE b.batch_id = v_po.batch_id AND b.status = 'open'
       AND NOT EXISTS (SELECT 1 FROM public.tbl_payout x
                        WHERE x.batch_id = b.batch_id AND x.status IN ('pending', 'sending'));

    CALL public.spo_audit_log_write('payout_mark_paid', p_actor_id, 'payout', p_payout_id::INTEGER, '{}'::jsonb);
    p_result := jsonb_build_object('ok', true);
END;
$$;
