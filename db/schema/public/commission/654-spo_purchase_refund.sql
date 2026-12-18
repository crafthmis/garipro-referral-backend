-- Refunds a paid purchase (no money is sent to the student). The purchase becomes refunded; its held and payable
-- commission rows become reversed; each batched or paid row gets a negative payable clawback row that the earner's
-- next payout nets off.
-- p_result = {"ok": bool, "reason": "not_found"|"not_paid" (when not ok), "reversed": n, "clawbacks": n}.
-- p_reason is not stored (the audit log holds ids and counts only).
CREATE OR REPLACE PROCEDURE public.spo_purchase_refund(
    IN p_purchase_id BIGINT,
    IN p_reason VARCHAR,
    IN p_actor_id INTEGER,
    OUT p_result jsonb
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_status VARCHAR;
    v_reversed INTEGER;
    v_claw INTEGER;
BEGIN
    SELECT status INTO v_status FROM public.tbl_purchase WHERE purchase_id = p_purchase_id FOR UPDATE;
    IF NOT FOUND THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'not_found');
        RETURN;
    END IF;
    IF v_status <> 'paid' THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'not_paid');
        RETURN;
    END IF;

    UPDATE public.tbl_purchase SET status = 'refunded', last_updated = CURRENT_TIMESTAMP
     WHERE purchase_id = p_purchase_id;

    UPDATE public.tbl_commission SET status = 'reversed', last_updated = CURRENT_TIMESTAMP
     WHERE purchase_id = p_purchase_id AND kind <> 'clawback' AND status IN ('held', 'payable');
    GET DIAGNOSTICS v_reversed = ROW_COUNT;

    INSERT INTO public.tbl_commission (purchase_id, usr_id, earner_role, kind, net_amount, gross_amount,
        wht_amount, wht_rate, status, reverses_commission_id, date_created, last_updated)
    SELECT c.purchase_id, c.usr_id, c.earner_role, 'clawback', -c.net_amount, -c.gross_amount,
           -c.wht_amount, c.wht_rate, 'payable', c.commission_id, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
      FROM public.tbl_commission c
     WHERE c.purchase_id = p_purchase_id AND c.kind <> 'clawback' AND c.status IN ('batched', 'paid')
    ON CONFLICT DO NOTHING;
    GET DIAGNOSTICS v_claw = ROW_COUNT;

    CALL public.spo_audit_log_write('purchase_refund', p_actor_id, 'purchase', p_purchase_id::INTEGER,
        jsonb_build_object('reversed', v_reversed, 'clawbacks', v_claw));
    p_result := jsonb_build_object('ok', true, 'reversed', v_reversed, 'clawbacks', v_claw);
END;
$$;
