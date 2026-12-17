-- Rejects a pending application with a free-text reason (1-500). The application and its files are
-- kept; a school it proposed is never created. Errors: P0404 application_not_found; P0409
-- application_not_pending; P0422 reason_required, reason_too_long.
CREATE OR REPLACE PROCEDURE public.spo_instructor_application_reject(
    IN p_app_id INTEGER,
    IN p_actor_id INTEGER,
    IN p_reason TEXT
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_reason TEXT := btrim(COALESCE(p_reason, ''));
    v_status TEXT;
BEGIN
    IF v_reason = '' THEN RAISE EXCEPTION 'reason_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_reason) > 500 THEN RAISE EXCEPTION 'reason_too_long' USING ERRCODE = 'P0422'; END IF;
    SELECT status INTO v_status FROM public.tbl_instructor_application WHERE app_id = p_app_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'application_not_found' USING ERRCODE = 'P0404'; END IF;
    IF v_status <> 'pending' THEN RAISE EXCEPTION 'application_not_pending' USING ERRCODE = 'P0409'; END IF;
    UPDATE public.tbl_instructor_application
       SET status = 'rejected', decision_reason = v_reason, decided_by = p_actor_id, decided_at = LOCALTIMESTAMP,
           last_updated = CURRENT_TIMESTAMP
     WHERE app_id = p_app_id;
    CALL public.spo_audit_log_write('instructor_application_reject', p_actor_id, 'instructor_application', p_app_id,
        jsonb_build_object('app_id', p_app_id));
END;
$$;
