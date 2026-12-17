-- Staff folds a duplicate school (p_from_id) into another (p_into_id) in ONE transaction.
-- Both rows are locked in id order so two crossing merges cannot deadlock.
-- Errors: P0422 same_school; P0404 school_not_found; P0409 school_merged (source already merged) and
-- target_merged (target is merged).
-- The source becomes status 'merged' with merged_into = target. Its live branches move to the target;
-- a branch whose normalised name already exists on the target is NOT moved: it becomes a merged
-- duplicate (status 'merged', merged_into = the target's branch) and stays under the old school row.
-- Instructor stage: every instructor profile of the source school moves to the target (each move is
-- recorded in tbl_instructor_placement_change, changed_by = the actor, the free-text branch stays) and
-- every PENDING application naming the source school is repointed. Decided applications keep the
-- school they were decided with. The Go service reads the instructors' contacts BEFORE the merge.
-- Returns the counts in the audit row (ids and counts only).
--
-- LATER STAGES MUST REPOINT school_id HERE: every table that stores a school_id or a school branch_id
-- (voucher purchases in R2/R3, anything added after) has to
-- be updated from p_from_id to p_into_id (and moved branch ids stay valid; duplicate branch ids map to
-- tbl_school_branch.merged_into) inside this procedure, before the audit call below.
CREATE OR REPLACE PROCEDURE public.spo_school_merge(IN p_from_id INTEGER, IN p_into_id INTEGER, IN p_actor_id INTEGER)
LANGUAGE plpgsql
AS $$
DECLARE
    v_from_status TEXT;
    v_into_status TEXT;
    v_found INTEGER;
    v_moved INTEGER := 0;
    v_duplicates INTEGER := 0;
    r RECORD;
    v_target_branch INTEGER;
    v_instructors INTEGER := 0;
    v_applications INTEGER := 0;
BEGIN
    IF p_from_id = p_into_id THEN RAISE EXCEPTION 'same_school' USING ERRCODE = 'P0422'; END IF;

    -- Lock both rows, lowest id first.
    SELECT count(*) INTO v_found FROM (
        SELECT school_id FROM public.tbl_school_registry
        WHERE school_id IN (p_from_id, p_into_id) ORDER BY school_id FOR UPDATE
    ) l;
    IF v_found < 2 THEN RAISE EXCEPTION 'school_not_found' USING ERRCODE = 'P0404'; END IF;

    SELECT status INTO v_from_status FROM public.tbl_school_registry WHERE school_id = p_from_id;
    SELECT status INTO v_into_status FROM public.tbl_school_registry WHERE school_id = p_into_id;
    IF v_from_status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;
    IF v_into_status = 'merged' THEN RAISE EXCEPTION 'target_merged' USING ERRCODE = 'P0409'; END IF;

    FOR r IN SELECT branch_id, normalised_name FROM public.tbl_school_branch
             WHERE school_id = p_from_id AND status <> 'merged' ORDER BY branch_id FOR UPDATE
    LOOP
        SELECT branch_id INTO v_target_branch FROM public.tbl_school_branch
        WHERE school_id = p_into_id AND status <> 'merged' AND normalised_name = r.normalised_name;
        IF FOUND THEN
            UPDATE public.tbl_school_branch SET status = 'merged', merged_into = v_target_branch, last_updated = CURRENT_TIMESTAMP
            WHERE branch_id = r.branch_id;
            v_duplicates := v_duplicates + 1;
        ELSE
            UPDATE public.tbl_school_branch SET school_id = p_into_id, last_updated = CURRENT_TIMESTAMP
            WHERE branch_id = r.branch_id;
            v_moved := v_moved + 1;
        END IF;
    END LOOP;

    -- Instructors move with the school; lock their rows first.
    PERFORM 1 FROM public.tbl_instructor_profile WHERE school_id = p_from_id ORDER BY ins_id FOR UPDATE;
    INSERT INTO public.tbl_instructor_placement_change
        (usr_id, old_school_id, new_school_id, old_branch_text, new_branch_text, changed_by, reason, date_created, last_updated)
    SELECT usr_id, p_from_id, p_into_id, branch_text, branch_text, p_actor_id, 'School merged into another school',
           LOCALTIMESTAMP, LOCALTIMESTAMP
    FROM public.tbl_instructor_profile WHERE school_id = p_from_id;
    UPDATE public.tbl_instructor_profile SET school_id = p_into_id, last_updated = CURRENT_TIMESTAMP WHERE school_id = p_from_id;
    GET DIAGNOSTICS v_instructors = ROW_COUNT;

    UPDATE public.tbl_instructor_application SET school_id = p_into_id, last_updated = CURRENT_TIMESTAMP
    WHERE school_id = p_from_id AND status = 'pending';
    GET DIAGNOSTICS v_applications = ROW_COUNT;

    UPDATE public.tbl_school_registry SET status = 'merged', merged_into = p_into_id, last_updated = CURRENT_TIMESTAMP
    WHERE school_id = p_from_id;

    CALL public.spo_audit_log_write('school_merge', p_actor_id, 'school', p_from_id,
        jsonb_build_object('from_id', p_from_id, 'into_id', p_into_id, 'branches_moved', v_moved, 'branches_duplicate', v_duplicates,
                           'instructors_moved', v_instructors, 'applications_moved', v_applications));
END;
$$;
