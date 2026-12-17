-- Staff marks a branch verified (idempotent). P0404 branch_not_found, P0409 branch_merged / school_merged.
CREATE OR REPLACE PROCEDURE public.spo_school_branch_verify(IN p_branch_id INTEGER, IN p_actor_id INTEGER)
LANGUAGE plpgsql
AS $$
DECLARE
    v_status TEXT;
    v_school_id INTEGER;
    v_school_status TEXT;
BEGIN
    SELECT status, school_id INTO v_status, v_school_id FROM public.tbl_school_branch WHERE branch_id = p_branch_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'branch_not_found' USING ERRCODE = 'P0404'; END IF;
    IF v_status = 'merged' THEN RAISE EXCEPTION 'branch_merged' USING ERRCODE = 'P0409'; END IF;
    SELECT status INTO v_school_status FROM public.tbl_school_registry WHERE school_id = v_school_id;
    IF v_school_status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;
    IF v_status = 'verified' THEN RETURN; END IF;
    UPDATE public.tbl_school_branch SET status = 'verified', last_updated = CURRENT_TIMESTAMP WHERE branch_id = p_branch_id;
    CALL public.spo_audit_log_write('school_branch_verify', p_actor_id, 'school_branch', p_branch_id,
        jsonb_build_object('branch_id', p_branch_id, 'school_id', v_school_id));
END;
$$;
