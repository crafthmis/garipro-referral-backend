-- Checks the metadata of a list value for its list type. Returns '' when valid, else a short message
-- (used by spo_lov_create and spo_lov_update, which raise invalid_metadata with it as DETAIL).
--   identification_documents: {pattern (a valid regular expression), hint?}
--   application_documents:    {mandatory: bool, image_only: bool, max_bytes: 1..5242880,
--                              formats: non-empty array of jpeg | png | pdf}
CREATE OR REPLACE FUNCTION public.fnc_lov_metadata_error(p_type_name TEXT, p_metadata JSONB)
RETURNS TEXT AS $$
DECLARE
    v_max NUMERIC;
BEGIN
    IF p_metadata IS NULL OR jsonb_typeof(p_metadata) <> 'object' THEN
        RETURN 'The metadata must be an object';
    END IF;
    IF p_type_name = 'identification_documents' THEN
        IF jsonb_typeof(p_metadata -> 'pattern') IS DISTINCT FROM 'string' OR btrim(p_metadata ->> 'pattern') = '' THEN
            RETURN 'The pattern is required';
        END IF;
        BEGIN
            PERFORM '' ~ (p_metadata ->> 'pattern');
        EXCEPTION WHEN OTHERS THEN
            RETURN 'The pattern is not a valid regular expression';
        END;
        IF p_metadata ? 'hint' AND jsonb_typeof(p_metadata -> 'hint') NOT IN ('string', 'null') THEN
            RETURN 'The hint must be text';
        END IF;
    ELSIF p_type_name = 'application_documents' THEN
        IF jsonb_typeof(p_metadata -> 'mandatory') IS DISTINCT FROM 'boolean' THEN
            RETURN 'mandatory must be true or false';
        END IF;
        IF jsonb_typeof(p_metadata -> 'image_only') IS DISTINCT FROM 'boolean' THEN
            RETURN 'image_only must be true or false';
        END IF;
        IF jsonb_typeof(p_metadata -> 'max_bytes') IS DISTINCT FROM 'number' THEN
            RETURN 'max_bytes must be a number';
        END IF;
        v_max := (p_metadata ->> 'max_bytes')::numeric;
        IF v_max <> trunc(v_max) OR v_max < 1 OR v_max > 5242880 THEN
            RETURN 'max_bytes must be a whole number from 1 to 5242880';
        END IF;
        IF jsonb_typeof(p_metadata -> 'formats') IS DISTINCT FROM 'array' OR jsonb_array_length(p_metadata -> 'formats') = 0
           OR EXISTS (SELECT 1 FROM jsonb_array_elements(p_metadata -> 'formats') f
                      WHERE jsonb_typeof(f) <> 'string' OR (f #>> '{}') NOT IN ('jpeg', 'png', 'pdf')) THEN
            RETURN 'formats must be a list of jpeg, png or pdf';
        END IF;
    END IF;
    RETURN '';
END;
$$ LANGUAGE plpgsql STABLE;

-- The values of a list as a JSON array [{lov_id, type, code, name, description, enabled, metadata}],
-- oldest first. p_include_disabled FALSE (or NULL) returns the enabled values only.
-- Errors: P0404 lov_type_not_found.
CREATE OR REPLACE FUNCTION public.fnc_get_lovs_by_type_name(p_type_name TEXT, p_include_disabled BOOLEAN)
RETURNS jsonb AS $$
DECLARE
    v_type_id INTEGER;
BEGIN
    SELECT lov_type_id INTO v_type_id FROM public.tbl_core_lov_type WHERE name = p_type_name;
    IF NOT FOUND THEN RAISE EXCEPTION 'lov_type_not_found' USING ERRCODE = 'P0404'; END IF;
    RETURN COALESCE((SELECT jsonb_agg(jsonb_build_object(
                'lov_id', l.lov_id,
                'type', p_type_name,
                'code', l.code,
                'name', l.name,
                'description', l.description,
                'enabled', l.enabled,
                'metadata', l.metadata) ORDER BY l.lov_id)
            FROM public.tbl_core_lov l
            WHERE l.lov_type_id = v_type_id AND (l.enabled OR COALESCE(p_include_disabled, FALSE))), '[]'::jsonb);
END;
$$ LANGUAGE plpgsql STABLE;

-- The lov_id of the default ID type (National ID, code national_id); NULL when it is not in the list.
CREATE OR REPLACE FUNCTION public.fnc_default_id_type_id()
RETURNS INTEGER AS $$
    SELECT l.lov_id FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
    WHERE t.name = 'identification_documents' AND l.code = 'national_id';
$$ LANGUAGE sql STABLE;
