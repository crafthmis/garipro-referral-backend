-- Saves an earner's own payout details. p_mpesa_phone and p_kra_pin arrive encrypted (deterministic), so they are
-- compared as stored. A changed number clears verified and holds payouts for p_hold_hours; a changed PIN only clears
-- verified. A first save has no previous number (number_changed false, no hold).
-- p_result = {"ok": true, "number_changed": bool, "previous_mpesa_phone": text|null}.
CREATE OR REPLACE PROCEDURE public.spo_payout_detail_save(
    IN p_usr_id INTEGER,
    IN p_mpesa_phone VARCHAR,
    IN p_kra_pin VARCHAR,
    IN p_hold_hours INTEGER,
    OUT p_result jsonb
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_old public.tbl_payout_detail%ROWTYPE;
    v_number_changed BOOLEAN := false;
    v_pin_changed BOOLEAN := false;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('payout_detail:' || p_usr_id::text));
    SELECT * INTO v_old FROM public.tbl_payout_detail WHERE usr_id = p_usr_id FOR UPDATE;

    IF NOT FOUND THEN
        INSERT INTO public.tbl_payout_detail (usr_id, mpesa_phone, kra_pin, verified, date_created, last_updated)
        VALUES (p_usr_id, p_mpesa_phone, p_kra_pin, false, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
        p_result := jsonb_build_object('ok', true, 'number_changed', false, 'previous_mpesa_phone', NULL);
    ELSE
        v_number_changed := v_old.mpesa_phone IS NOT NULL AND v_old.mpesa_phone IS DISTINCT FROM p_mpesa_phone;
        v_pin_changed := v_old.kra_pin IS DISTINCT FROM p_kra_pin;
        IF v_old.mpesa_phone IS NULL AND p_mpesa_phone IS NOT NULL THEN v_pin_changed := true; END IF;

        IF v_number_changed OR v_pin_changed THEN
            UPDATE public.tbl_payout_detail
               SET mpesa_phone = p_mpesa_phone,
                   kra_pin = p_kra_pin,
                   verified = false,
                   verified_by = NULL,
                   verified_at = NULL,
                   payout_hold_until = CASE WHEN v_number_changed
                       THEN LOCALTIMESTAMP + make_interval(hours => GREATEST(COALESCE(p_hold_hours, 0), 0))
                       ELSE payout_hold_until END,
                   last_updated = CURRENT_TIMESTAMP
             WHERE usr_id = p_usr_id;
        END IF;
        p_result := jsonb_build_object('ok', true, 'number_changed', v_number_changed,
            'previous_mpesa_phone', CASE WHEN v_number_changed THEN to_jsonb(v_old.mpesa_phone) ELSE NULL END);
    END IF;

    CALL public.spo_audit_log_write('payout_detail_save', p_usr_id, 'payout_detail', p_usr_id,
        jsonb_build_object('number_changed', v_number_changed));
END;
$$;
