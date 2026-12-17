-- Staff list of instructors, newest first: {items, total, limit, offset}. p_status NULL or '' = all,
-- else active | suspended (P0422 invalid_status). Search as fnc_list_instructor_applications: p_q is a
-- substring of the name, the p_q_* values are exact matches on ciphertext.
CREATE OR REPLACE FUNCTION public.fnc_list_instructors(
    p_status TEXT,
    p_q TEXT,
    p_q_email TEXT,
    p_q_phone TEXT,
    p_q_national_id_number TEXT,
    p_q_licence_number TEXT,
    p_limit INTEGER,
    p_offset INTEGER
) RETURNS jsonb AS $$
DECLARE
    v_status TEXT := NULLIF(btrim(COALESCE(p_status, '')), '');
    v_q TEXT := NULLIF(btrim(COALESCE(p_q, '')), '');
    v_like TEXT;
    v_search BOOLEAN;
    v_limit INTEGER := CASE WHEN p_limit = 0 THEN NULL ELSE LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200) END; -- 0 = no limit
    v_offset INTEGER := GREATEST(COALESCE(p_offset, 0), 0);
    v_items jsonb;
    v_total INTEGER;
BEGIN
    IF v_status IS NOT NULL AND v_status NOT IN ('active', 'suspended') THEN
        RAISE EXCEPTION 'invalid_status' USING ERRCODE = 'P0422';
    END IF;
    v_search := v_q IS NOT NULL OR p_q_email IS NOT NULL OR p_q_phone IS NOT NULL
                OR p_q_national_id_number IS NOT NULL OR p_q_licence_number IS NOT NULL;
    IF v_q IS NOT NULL THEN
        v_like := '%' || replace(replace(replace(v_q, '\', '\\'), '%', '\%'), '_', '\_') || '%';
    END IF;

    SELECT count(*)::int INTO v_total
    FROM public.tbl_instructor_profile p JOIN public.tbl_user u ON u.usr_id = p.usr_id
    WHERE (v_status IS NULL OR p.status = v_status)
      AND (NOT v_search
           OR (v_like IS NOT NULL AND ((u.first_name || ' ' || u.last_name) ILIKE v_like ESCAPE '\'
                                       OR (u.last_name || ' ' || u.first_name) ILIKE v_like ESCAPE '\'))
           OR (p_q_email IS NOT NULL AND u.email = p_q_email)
           OR (p_q_phone IS NOT NULL AND u.phone = p_q_phone)
           OR (p_q_national_id_number IS NOT NULL AND p.national_id_number = p_q_national_id_number)
           OR (p_q_licence_number IS NOT NULL AND p.licence_number = p_q_licence_number));

    SELECT COALESCE(jsonb_agg(public.fnc_instructor_json(t.usr_id) ORDER BY t.date_created DESC, t.usr_id DESC), '[]'::jsonb)
    INTO v_items
    FROM (
        SELECT p.usr_id, p.date_created
        FROM public.tbl_instructor_profile p JOIN public.tbl_user u ON u.usr_id = p.usr_id
        WHERE (v_status IS NULL OR p.status = v_status)
          AND (NOT v_search
               OR (v_like IS NOT NULL AND ((u.first_name || ' ' || u.last_name) ILIKE v_like ESCAPE '\'
                                           OR (u.last_name || ' ' || u.first_name) ILIKE v_like ESCAPE '\'))
               OR (p_q_email IS NOT NULL AND u.email = p_q_email)
               OR (p_q_phone IS NOT NULL AND u.phone = p_q_phone)
               OR (p_q_national_id_number IS NOT NULL AND p.national_id_number = p_q_national_id_number)
               OR (p_q_licence_number IS NOT NULL AND p.licence_number = p_q_licence_number))
        ORDER BY p.date_created DESC, p.usr_id DESC
        LIMIT v_limit OFFSET v_offset
    ) t;
    RETURN jsonb_build_object('items', v_items, 'total', v_total, 'limit', COALESCE(v_limit, 0), 'offset', v_offset);
END;
$$ LANGUAGE plpgsql STABLE;
