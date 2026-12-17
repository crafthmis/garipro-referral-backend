-- Staff edits a registry school (name, town, county, licence number) with a reason, recorded in
-- tbl_school_edit. A NULL argument keeps the stored value; for the licence number '' clears it.
-- Errors: P0404 school_not_found; P0409 school_merged; P0409 school_exists with DETAIL = the id of the
-- clashing live school (same normalised name, or the same name without filler words such as
-- "driving school", in the county); P0422 reason_required, reason_too_long, no_change and the
-- validation words of spo_school_propose (name_required, name_too_long, invalid_name,
-- county_required, town_too_long, licence_number_too_long); SQLSTATE 22023 invalid_county when the county CODE
-- changes to a value that is not an enabled value of the counties list (an unchanged county is not re-checked).
CREATE OR REPLACE PROCEDURE public.spo_school_edit(
    IN p_school_id INTEGER,
    IN p_actor_id INTEGER,
    IN p_reason TEXT,
    IN p_name TEXT,
    IN p_town TEXT,
    IN p_county TEXT,
    IN p_licence_number TEXT
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_reason TEXT := btrim(COALESCE(p_reason, ''));
    s public.tbl_school_registry%ROWTYPE;
    v_name TEXT;
    v_town TEXT;
    v_county TEXT;
    v_licence TEXT;
    v_norm TEXT;
    v_loose TEXT;
    v_clash INTEGER;
    v_changes JSONB := '{}'::jsonb;
    v_fields JSONB;
BEGIN
    IF v_reason = '' THEN RAISE EXCEPTION 'reason_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_reason) > 500 THEN RAISE EXCEPTION 'reason_too_long' USING ERRCODE = 'P0422'; END IF;

    SELECT * INTO s FROM public.tbl_school_registry WHERE school_id = p_school_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'school_not_found' USING ERRCODE = 'P0404'; END IF;
    IF s.status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;

    v_name := CASE WHEN p_name IS NULL THEN s.name ELSE btrim(regexp_replace(p_name, '\s+', ' ', 'g')) END;
    v_town := CASE WHEN p_town IS NULL THEN s.town ELSE btrim(p_town) END;
    v_county := CASE WHEN p_county IS NULL THEN s.county ELSE btrim(p_county) END;
    v_licence := CASE WHEN p_licence_number IS NULL THEN s.licence_number ELSE NULLIF(btrim(p_licence_number), '') END;

    IF v_name = '' THEN RAISE EXCEPTION 'name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_name) > 150 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_county = '' THEN RAISE EXCEPTION 'county_required' USING ERRCODE = 'P0422'; END IF;
    IF v_county IS DISTINCT FROM s.county AND NOT public.fnc_county_enabled(v_county) THEN RAISE EXCEPTION 'invalid_county' USING ERRCODE = '22023'; END IF;
    IF length(v_town) > 100 THEN RAISE EXCEPTION 'town_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_licence IS NOT NULL AND length(v_licence) > 50 THEN RAISE EXCEPTION 'licence_number_too_long' USING ERRCODE = 'P0422'; END IF;
    v_norm := public.fnc_normalise_school_name(v_name);
    IF v_norm = '' THEN RAISE EXCEPTION 'invalid_name' USING ERRCODE = 'P0422'; END IF;
    v_loose := public.fnc_normalise_school_name(v_name, TRUE);

    IF v_name IS DISTINCT FROM s.name THEN v_changes := v_changes || jsonb_build_object('name', jsonb_build_object('old', s.name, 'new', v_name)); END IF;
    IF v_town IS DISTINCT FROM s.town THEN v_changes := v_changes || jsonb_build_object('town', jsonb_build_object('old', s.town, 'new', v_town)); END IF;
    IF v_county IS DISTINCT FROM s.county THEN v_changes := v_changes || jsonb_build_object('county', jsonb_build_object('old', s.county, 'new', v_county)); END IF;
    IF v_licence IS DISTINCT FROM s.licence_number THEN v_changes := v_changes || jsonb_build_object('licence_number', jsonb_build_object('old', s.licence_number, 'new', v_licence)); END IF;
    IF v_changes = '{}'::jsonb THEN RAISE EXCEPTION 'no_change' USING ERRCODE = 'P0422'; END IF;

    SELECT o.school_id INTO v_clash
    FROM public.tbl_school_registry o
    WHERE o.status <> 'merged' AND o.school_id <> p_school_id AND lower(o.county) = lower(v_county)
      AND (o.normalised_name = v_norm OR public.fnc_normalise_school_name(o.name, TRUE) = v_loose)
    ORDER BY (o.normalised_name = v_norm) DESC, o.school_id
    LIMIT 1;
    IF FOUND THEN
        RAISE EXCEPTION 'school_exists' USING ERRCODE = 'P0409', DETAIL = v_clash::text;
    END IF;

    BEGIN
        UPDATE public.tbl_school_registry
           SET name = v_name, normalised_name = v_norm, town = v_town, county = v_county,
               licence_number = v_licence, last_updated = CURRENT_TIMESTAMP
         WHERE school_id = p_school_id;
    EXCEPTION WHEN unique_violation THEN
        SELECT o.school_id INTO v_clash FROM public.tbl_school_registry o
        WHERE o.status <> 'merged' AND o.school_id <> p_school_id AND lower(o.county) = lower(v_county) AND o.normalised_name = v_norm;
        RAISE EXCEPTION 'school_exists' USING ERRCODE = 'P0409', DETAIL = COALESCE(v_clash::text, '');
    END;

    INSERT INTO public.tbl_school_edit (school_id, edited_by, reason, changes, date_created, last_updated)
    VALUES (p_school_id, p_actor_id, v_reason, v_changes, LOCALTIMESTAMP, LOCALTIMESTAMP);

    SELECT jsonb_agg(k) INTO v_fields FROM jsonb_object_keys(v_changes) k;
    CALL public.spo_audit_log_write('school_edit', p_actor_id, 'school', p_school_id,
        jsonb_build_object('school_id', p_school_id, 'fields', v_fields));
END;
$$;
