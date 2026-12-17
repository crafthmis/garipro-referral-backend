-- Staff marks a school verified (idempotent). P0404 school_not_found, P0409 school_merged.
CREATE OR REPLACE PROCEDURE public.spo_school_verify(IN p_school_id INTEGER, IN p_actor_id INTEGER)
LANGUAGE plpgsql
AS $$
DECLARE
    v_status TEXT;
BEGIN
    SELECT status INTO v_status FROM public.tbl_school_registry WHERE school_id = p_school_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'school_not_found' USING ERRCODE = 'P0404'; END IF;
    IF v_status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;
    IF v_status = 'verified' THEN RETURN; END IF;
    UPDATE public.tbl_school_registry SET status = 'verified', last_updated = CURRENT_TIMESTAMP WHERE school_id = p_school_id;
    CALL public.spo_audit_log_write('school_verify', p_actor_id, 'school', p_school_id, jsonb_build_object('school_id', p_school_id));
END;
$$;
