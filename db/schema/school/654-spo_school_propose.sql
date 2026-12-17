-- An instructor or admin adds a school that is missing from the registry. It starts unverified and is
-- usable at once. When a live school with the same normalised name (or the same name once filler words
-- such as "driving school" are dropped) exists in the county, that school is returned with
-- p_existing = TRUE and nothing is written.
-- Errors (P0422 validation, the code word is the message): name_required, name_too_long, invalid_name,
-- county_required, town_too_long, licence_number_too_long; SQLSTATE 22023 invalid_county (p_county must be the
-- code of an enabled value of the counties list).
CREATE OR REPLACE PROCEDURE public.spo_school_propose(
    IN p_name TEXT,
    IN p_town TEXT,
    IN p_county TEXT,
    IN p_licence_number TEXT,
    IN p_actor_id INTEGER,
    OUT p_school_id INTEGER,
    OUT p_existing BOOLEAN
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_name TEXT := btrim(regexp_replace(COALESCE(p_name, ''), '\s+', ' ', 'g'));
    v_town TEXT := btrim(COALESCE(p_town, ''));
    v_county TEXT := btrim(COALESCE(p_county, ''));
    v_licence TEXT := NULLIF(btrim(COALESCE(p_licence_number, '')), '');
    v_norm TEXT;
    v_loose TEXT;
BEGIN
    IF v_name = '' THEN RAISE EXCEPTION 'name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_name) > 150 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_county = '' THEN RAISE EXCEPTION 'county_required' USING ERRCODE = 'P0422'; END IF;
    IF NOT public.fnc_county_enabled(v_county) THEN RAISE EXCEPTION 'invalid_county' USING ERRCODE = '22023'; END IF;
    IF length(v_town) > 100 THEN RAISE EXCEPTION 'town_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_licence IS NOT NULL AND length(v_licence) > 50 THEN RAISE EXCEPTION 'licence_number_too_long' USING ERRCODE = 'P0422'; END IF;
    v_norm := public.fnc_normalise_school_name(v_name);
    IF v_norm = '' THEN RAISE EXCEPTION 'invalid_name' USING ERRCODE = 'P0422'; END IF;
    v_loose := public.fnc_normalise_school_name(v_name, TRUE);

    SELECT s.school_id INTO p_school_id
    FROM public.tbl_school_registry s
    WHERE s.status <> 'merged' AND lower(s.county) = lower(v_county)
      AND (s.normalised_name = v_norm OR public.fnc_normalise_school_name(s.name, TRUE) = v_loose)
    ORDER BY (s.normalised_name = v_norm) DESC, s.school_id
    LIMIT 1;
    IF FOUND THEN
        p_existing := TRUE;
        RETURN;
    END IF;

    BEGIN
        INSERT INTO public.tbl_school_registry(name, normalised_name, town, county, licence_number, status, created_by, date_created, last_updated)
        VALUES (v_name, v_norm, v_town, v_county, v_licence, 'unverified', p_actor_id, LOCALTIMESTAMP, LOCALTIMESTAMP)
        RETURNING school_id INTO p_school_id;
        p_existing := FALSE;
    EXCEPTION WHEN unique_violation THEN
        -- Someone added the same school a moment ago: return theirs.
        SELECT s.school_id INTO p_school_id
        FROM public.tbl_school_registry s
        WHERE s.status <> 'merged' AND lower(s.county) = lower(v_county) AND s.normalised_name = v_norm;
        p_existing := TRUE;
        RETURN;
    END;

    CALL public.spo_audit_log_write('school_propose', p_actor_id, 'school', p_school_id, jsonb_build_object('school_id', p_school_id));
END;
$$;
