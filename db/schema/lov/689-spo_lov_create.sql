-- Adds a value to a list (admin). The code is the stable key: 1-20 characters of a-z, 0-9 and
-- underscore. Errors: P0404 lov_type_not_found; P0409 lov_exists; P0422 invalid_code, name_required,
-- name_too_long, description_too_long, invalid_metadata (DETAIL = what is wrong).
CREATE OR REPLACE PROCEDURE public.spo_lov_create(
    IN p_type_name TEXT,
    IN p_code TEXT,
    IN p_name TEXT,
    IN p_description TEXT,
    IN p_enabled BOOLEAN,
    IN p_metadata JSONB,
    IN p_actor_id INTEGER,
    OUT p_lov_id INTEGER
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_type_id INTEGER;
    v_code TEXT := btrim(COALESCE(p_code, ''));
    v_name TEXT := btrim(COALESCE(p_name, ''));
    v_description TEXT := NULLIF(btrim(COALESCE(p_description, '')), '');
    v_error TEXT;
BEGIN
    SELECT lov_type_id INTO v_type_id FROM public.tbl_core_lov_type WHERE name = p_type_name;
    IF NOT FOUND THEN RAISE EXCEPTION 'lov_type_not_found' USING ERRCODE = 'P0404'; END IF;
    IF v_code !~ '^[a-z0-9_]{1,20}$' THEN RAISE EXCEPTION 'invalid_code' USING ERRCODE = 'P0422'; END IF;
    IF v_name = '' THEN RAISE EXCEPTION 'name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_name) > 100 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_description IS NOT NULL AND length(v_description) > 300 THEN RAISE EXCEPTION 'description_too_long' USING ERRCODE = 'P0422'; END IF;
    v_error := public.fnc_lov_metadata_error(p_type_name, p_metadata);
    IF v_error <> '' THEN RAISE EXCEPTION 'invalid_metadata' USING ERRCODE = 'P0422', DETAIL = v_error; END IF;
    IF EXISTS (SELECT 1 FROM public.tbl_core_lov WHERE lov_type_id = v_type_id AND code = v_code) THEN
        RAISE EXCEPTION 'lov_exists' USING ERRCODE = 'P0409';
    END IF;
    INSERT INTO public.tbl_core_lov (lov_type_id, code, name, description, enabled, metadata, date_created, last_updated)
    VALUES (v_type_id, v_code, v_name, v_description, COALESCE(p_enabled, TRUE), p_metadata, LOCALTIMESTAMP, LOCALTIMESTAMP)
    RETURNING lov_id INTO p_lov_id;
    CALL public.spo_audit_log_write('lov_create', p_actor_id, 'lov', p_lov_id, jsonb_build_object('lov_id', p_lov_id));
END;
$$;
