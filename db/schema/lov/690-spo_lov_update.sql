-- Edits a value of a list (admin). A NULL argument keeps the stored value; p_description_given TRUE
-- sets the description to p_description ('' clears it). The code cannot change. Values equal to the
-- stored ones are ignored; nothing left to change is P0422 no_change.
-- Errors: P0404 lov_type_not_found, lov_not_found (also when the value belongs to another list);
-- P0422 name_required, name_too_long, description_too_long, invalid_metadata (DETAIL), no_change.
CREATE OR REPLACE PROCEDURE public.spo_lov_update(
    IN p_type_name TEXT,
    IN p_lov_id INTEGER,
    IN p_name TEXT,
    IN p_description TEXT,
    IN p_description_given BOOLEAN,
    IN p_enabled BOOLEAN,
    IN p_metadata JSONB,
    IN p_actor_id INTEGER
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_type_id INTEGER;
    l public.tbl_core_lov%ROWTYPE;
    v_name TEXT;
    v_description TEXT;
    v_enabled BOOLEAN;
    v_metadata JSONB;
    v_error TEXT;
BEGIN
    SELECT lov_type_id INTO v_type_id FROM public.tbl_core_lov_type WHERE name = p_type_name;
    IF NOT FOUND THEN RAISE EXCEPTION 'lov_type_not_found' USING ERRCODE = 'P0404'; END IF;
    SELECT * INTO l FROM public.tbl_core_lov WHERE lov_id = p_lov_id AND lov_type_id = v_type_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'lov_not_found' USING ERRCODE = 'P0404'; END IF;

    v_name := CASE WHEN p_name IS NULL THEN l.name ELSE btrim(p_name) END;
    v_description := CASE WHEN COALESCE(p_description_given, FALSE) THEN NULLIF(btrim(COALESCE(p_description, '')), '') ELSE l.description END;
    v_enabled := COALESCE(p_enabled, l.enabled);
    v_metadata := COALESCE(p_metadata, l.metadata);

    IF v_name = '' THEN RAISE EXCEPTION 'name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_name) > 100 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_description IS NOT NULL AND length(v_description) > 300 THEN RAISE EXCEPTION 'description_too_long' USING ERRCODE = 'P0422'; END IF;
    IF p_metadata IS NOT NULL THEN
        v_error := public.fnc_lov_metadata_error(p_type_name, v_metadata);
        IF v_error <> '' THEN RAISE EXCEPTION 'invalid_metadata' USING ERRCODE = 'P0422', DETAIL = v_error; END IF;
    END IF;
    IF v_name = l.name AND v_description IS NOT DISTINCT FROM l.description AND v_enabled = l.enabled AND v_metadata = l.metadata THEN
        RAISE EXCEPTION 'no_change' USING ERRCODE = 'P0422';
    END IF;

    UPDATE public.tbl_core_lov
       SET name = v_name, description = v_description, enabled = v_enabled, metadata = v_metadata, last_updated = CURRENT_TIMESTAMP
     WHERE lov_id = p_lov_id;
    CALL public.spo_audit_log_write('lov_update', p_actor_id, 'lov', p_lov_id, jsonb_build_object('lov_id', p_lov_id));
END;
$$;
