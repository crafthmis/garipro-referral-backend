-- The instructor sets or clears their own free-text branch (NULL or blank clears). No reason. The
-- change is recorded in tbl_instructor_placement_change (school unchanged, reason NULL).
-- Errors: P0404 instructor_not_found; P0422 branch_text_too_long, no_change.
CREATE OR REPLACE PROCEDURE public.spo_instructor_set_branch(
    IN p_usr_id INTEGER,
    IN p_actor_id INTEGER,
    IN p_branch_text TEXT
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_branch TEXT := NULLIF(btrim(COALESCE(p_branch_text, '')), '');
    p public.tbl_instructor_profile%ROWTYPE;
BEGIN
    IF v_branch IS NOT NULL AND length(v_branch) > 150 THEN RAISE EXCEPTION 'branch_text_too_long' USING ERRCODE = 'P0422'; END IF;
    SELECT * INTO p FROM public.tbl_instructor_profile WHERE usr_id = p_usr_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'instructor_not_found' USING ERRCODE = 'P0404'; END IF;
    IF v_branch IS NOT DISTINCT FROM p.branch_text THEN RAISE EXCEPTION 'no_change' USING ERRCODE = 'P0422'; END IF;
    UPDATE public.tbl_instructor_profile SET branch_text = v_branch, last_updated = CURRENT_TIMESTAMP WHERE usr_id = p_usr_id;
    INSERT INTO public.tbl_instructor_placement_change
        (usr_id, old_school_id, new_school_id, old_branch_text, new_branch_text, changed_by, reason, date_created, last_updated)
    VALUES (p_usr_id, p.school_id, p.school_id, p.branch_text, v_branch, p_actor_id, NULL, LOCALTIMESTAMP, LOCALTIMESTAMP);
    CALL public.spo_audit_log_write('instructor_set_branch', p_actor_id, 'instructor', p_usr_id, jsonb_build_object('usr_id', p_usr_id));
END;
$$;
