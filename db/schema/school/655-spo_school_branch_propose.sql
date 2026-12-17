-- Adds a branch to a school (unverified, usable at once). A live branch of the same school with the
-- same normalised name is returned with p_existing = TRUE instead. The school must exist and not be
-- merged (P0404 school_not_found, P0409 school_merged). Validation errors as spo_school_propose.
CREATE OR REPLACE PROCEDURE public.spo_school_branch_propose(
    IN p_school_id INTEGER,
    IN p_name TEXT,
    IN p_town TEXT,
    IN p_county TEXT,
    IN p_actor_id INTEGER,
    OUT p_branch_id INTEGER,
    OUT p_existing BOOLEAN
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_name TEXT := btrim(regexp_replace(COALESCE(p_name, ''), '\s+', ' ', 'g'));
    v_town TEXT := btrim(COALESCE(p_town, ''));
    v_county TEXT := btrim(COALESCE(p_county, ''));
    v_status TEXT;
    v_norm TEXT;
BEGIN
    IF v_name = '' THEN RAISE EXCEPTION 'name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_name) > 150 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_county = '' THEN RAISE EXCEPTION 'county_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_county) > 100 THEN RAISE EXCEPTION 'county_too_long' USING ERRCODE = 'P0422'; END IF;
    IF length(v_town) > 100 THEN RAISE EXCEPTION 'town_too_long' USING ERRCODE = 'P0422'; END IF;
    v_norm := public.fnc_normalise_school_name(v_name);
    IF v_norm = '' THEN RAISE EXCEPTION 'invalid_name' USING ERRCODE = 'P0422'; END IF;

    SELECT status INTO v_status FROM public.tbl_school_registry WHERE school_id = p_school_id FOR SHARE;
    IF NOT FOUND THEN RAISE EXCEPTION 'school_not_found' USING ERRCODE = 'P0404'; END IF;
    IF v_status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;

    SELECT b.branch_id INTO p_branch_id FROM public.tbl_school_branch b
    WHERE b.school_id = p_school_id AND b.status <> 'merged' AND b.normalised_name = v_norm;
    IF FOUND THEN
        p_existing := TRUE;
        RETURN;
    END IF;

    BEGIN
        INSERT INTO public.tbl_school_branch(school_id, name, normalised_name, town, county, status, created_by, date_created, last_updated)
        VALUES (p_school_id, v_name, v_norm, v_town, v_county, 'unverified', p_actor_id, LOCALTIMESTAMP, LOCALTIMESTAMP)
        RETURNING branch_id INTO p_branch_id;
        p_existing := FALSE;
    EXCEPTION WHEN unique_violation THEN
        SELECT b.branch_id INTO p_branch_id FROM public.tbl_school_branch b
        WHERE b.school_id = p_school_id AND b.status <> 'merged' AND b.normalised_name = v_norm;
        p_existing := TRUE;
        RETURN;
    END;

    CALL public.spo_audit_log_write('school_branch_propose', p_actor_id, 'school_branch', p_branch_id,
        jsonb_build_object('branch_id', p_branch_id, 'school_id', p_school_id));
END;
$$;
