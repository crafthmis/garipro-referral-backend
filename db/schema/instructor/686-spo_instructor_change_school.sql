-- Changes an instructor's school, at once, and records it in tbl_instructor_placement_change. Used by
-- the instructor (p_actor_id = p_usr_id, p_reason NULL) and by staff (a reason of 1-500 is required by
-- the Go layer; here it is validated when given). The school is p_school_id (live school) OR a
-- proposal p_new_school_* created now (created_by = the actor, unverified, usable at once; an
-- existing match is used instead). The branch is cleared when the school changes unless
-- p_branch_given sets it ('' clears); with an unchanged school and p_branch_given FALSE the branch
-- stays. Staff may also change the branch alone (no school given).
-- Errors: P0404 instructor_not_found, school_not_found; P0409 school_merged; P0422 reason_too_long,
-- invalid_school_choice (both given), no_change, branch_text_too_long and the school validation
-- words of spo_school_propose.
CREATE OR REPLACE PROCEDURE public.spo_instructor_change_school(
    IN p_usr_id INTEGER,
    IN p_actor_id INTEGER,
    IN p_reason TEXT,
    IN p_school_id INTEGER,
    IN p_new_school_name TEXT,
    IN p_new_school_town TEXT,
    IN p_new_school_county TEXT,
    IN p_new_school_licence_number TEXT,
    IN p_branch_text TEXT,
    IN p_branch_given BOOLEAN
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_reason TEXT := NULLIF(btrim(COALESCE(p_reason, '')), '');
    v_new_name TEXT := NULLIF(btrim(COALESCE(p_new_school_name, '')), '');
    p public.tbl_instructor_profile%ROWTYPE;
    v_target INTEGER;
    v_status TEXT;
    v_existing BOOLEAN;
    v_branch TEXT;
    v_changed_school BOOLEAN;
BEGIN
    IF v_reason IS NOT NULL AND length(v_reason) > 500 THEN RAISE EXCEPTION 'reason_too_long' USING ERRCODE = 'P0422'; END IF;
    IF p_school_id IS NOT NULL AND v_new_name IS NOT NULL THEN RAISE EXCEPTION 'invalid_school_choice' USING ERRCODE = 'P0422'; END IF;

    SELECT * INTO p FROM public.tbl_instructor_profile WHERE usr_id = p_usr_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'instructor_not_found' USING ERRCODE = 'P0404'; END IF;

    IF p_school_id IS NOT NULL THEN
        SELECT status INTO v_status FROM public.tbl_school_registry WHERE school_id = p_school_id FOR SHARE;
        IF NOT FOUND THEN RAISE EXCEPTION 'school_not_found' USING ERRCODE = 'P0404'; END IF;
        IF v_status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;
        v_target := p_school_id;
    ELSIF v_new_name IS NOT NULL THEN
        CALL public.spo_school_propose(v_new_name, p_new_school_town, p_new_school_county, p_new_school_licence_number,
                                       p_actor_id, v_target, v_existing);
    ELSE
        v_target := p.school_id;
    END IF;
    v_changed_school := v_target <> p.school_id;

    IF COALESCE(p_branch_given, FALSE) THEN
        v_branch := NULLIF(btrim(COALESCE(p_branch_text, '')), '');
    ELSIF v_changed_school THEN
        v_branch := NULL;
    ELSE
        v_branch := p.branch_text;
    END IF;
    IF v_branch IS NOT NULL AND length(v_branch) > 150 THEN RAISE EXCEPTION 'branch_text_too_long' USING ERRCODE = 'P0422'; END IF;

    IF NOT v_changed_school AND v_branch IS NOT DISTINCT FROM p.branch_text THEN
        RAISE EXCEPTION 'no_change' USING ERRCODE = 'P0422';
    END IF;

    UPDATE public.tbl_instructor_profile SET school_id = v_target, branch_text = v_branch, last_updated = CURRENT_TIMESTAMP
     WHERE usr_id = p_usr_id;
    INSERT INTO public.tbl_instructor_placement_change
        (usr_id, old_school_id, new_school_id, old_branch_text, new_branch_text, changed_by, reason, date_created, last_updated)
    VALUES (p_usr_id, p.school_id, v_target, p.branch_text, v_branch, p_actor_id, v_reason, LOCALTIMESTAMP, LOCALTIMESTAMP);
    CALL public.spo_audit_log_write('instructor_change_school', p_actor_id, 'instructor', p_usr_id,
        jsonb_build_object('usr_id', p_usr_id, 'old_school_id', p.school_id, 'new_school_id', v_target));
END;
$$;
