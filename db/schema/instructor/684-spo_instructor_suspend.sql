-- Suspends an instructor: the profile becomes suspended, the account loses its login
-- (tbl_user.enabled = FALSE; the next request is refused account_disabled) and the event is recorded
-- with reason (1-500), source (1-300, free text) and the actor. Codes already given out keep working
-- (nothing about invites is touched here). Errors: P0404 instructor_not_found; P0409
-- already_suspended; P0422 reason_required, reason_too_long, source_required, source_too_long.
CREATE OR REPLACE PROCEDURE public.spo_instructor_suspend(
    IN p_usr_id INTEGER,
    IN p_actor_id INTEGER,
    IN p_reason TEXT,
    IN p_source TEXT
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_reason TEXT := btrim(COALESCE(p_reason, ''));
    v_source TEXT := btrim(COALESCE(p_source, ''));
    v_status TEXT;
BEGIN
    IF v_reason = '' THEN RAISE EXCEPTION 'reason_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_reason) > 500 THEN RAISE EXCEPTION 'reason_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_source = '' THEN RAISE EXCEPTION 'source_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_source) > 300 THEN RAISE EXCEPTION 'source_too_long' USING ERRCODE = 'P0422'; END IF;
    SELECT status INTO v_status FROM public.tbl_instructor_profile WHERE usr_id = p_usr_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'instructor_not_found' USING ERRCODE = 'P0404'; END IF;
    IF v_status = 'suspended' THEN RAISE EXCEPTION 'already_suspended' USING ERRCODE = 'P0409'; END IF;
    UPDATE public.tbl_instructor_profile SET status = 'suspended', last_updated = CURRENT_TIMESTAMP WHERE usr_id = p_usr_id;
    UPDATE public.tbl_user SET enabled = FALSE, last_updated = CURRENT_TIMESTAMP WHERE usr_id = p_usr_id;
    INSERT INTO public.tbl_instructor_status_event (usr_id, action, reason, source, acted_by, date_created, last_updated)
    VALUES (p_usr_id, 'suspend', v_reason, v_source, p_actor_id, LOCALTIMESTAMP, LOCALTIMESTAMP);
    CALL public.spo_audit_log_write('instructor_suspend', p_actor_id, 'instructor', p_usr_id, jsonb_build_object('usr_id', p_usr_id));
END;
$$;
