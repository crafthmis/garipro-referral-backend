-- Staff marks an earner's payout details verified.
-- p_result = {"ok": bool, "reason": "not_found"|"kra_pin_required"|"mpesa_phone_required" (when not ok)}.
CREATE OR REPLACE PROCEDURE public.spo_payout_detail_verify(
    IN p_usr_id INTEGER,
    IN p_actor_id INTEGER,
    OUT p_result jsonb
)
LANGUAGE plpgsql
AS $$
DECLARE
    v public.tbl_payout_detail%ROWTYPE;
BEGIN
    SELECT * INTO v FROM public.tbl_payout_detail WHERE usr_id = p_usr_id FOR UPDATE;
    IF NOT FOUND THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'not_found');
        RETURN;
    END IF;
    IF COALESCE(v.kra_pin, '') = '' THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'kra_pin_required');
        RETURN;
    END IF;
    IF COALESCE(v.mpesa_phone, '') = '' THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'mpesa_phone_required');
        RETURN;
    END IF;

    UPDATE public.tbl_payout_detail
       SET verified = true, verified_by = p_actor_id, verified_at = LOCALTIMESTAMP, last_updated = CURRENT_TIMESTAMP
     WHERE usr_id = p_usr_id;

    CALL public.spo_audit_log_write('payout_detail_verify', p_actor_id, 'payout_detail', p_usr_id, '{}'::jsonb);
    p_result := jsonb_build_object('ok', true);
END;
$$;
