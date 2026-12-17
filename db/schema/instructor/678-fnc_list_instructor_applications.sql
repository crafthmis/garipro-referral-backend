-- Staff list of applications, newest first: {items, total, limit, offset}. p_status NULL or '' = all.
-- Search: p_q is matched (substring, case-insensitive, % _ \ escaped) against the first and last name;
-- p_q_email, p_q_phone, p_q_national_id_number and p_q_licence_number are EXACT matches and arrive as
-- ciphertext (NULL = not tried). A row matches when any given test matches; no test at all = no search.
-- P0422 invalid_status for an unknown status.
CREATE OR REPLACE FUNCTION public.fnc_list_instructor_applications(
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
    IF v_status IS NOT NULL AND v_status NOT IN ('pending', 'approved', 'rejected') THEN
        RAISE EXCEPTION 'invalid_status' USING ERRCODE = 'P0422';
    END IF;
    v_search := v_q IS NOT NULL OR p_q_email IS NOT NULL OR p_q_phone IS NOT NULL
                OR p_q_national_id_number IS NOT NULL OR p_q_licence_number IS NOT NULL;
    IF v_q IS NOT NULL THEN
        v_like := '%' || replace(replace(replace(v_q, '\', '\\'), '%', '\%'), '_', '\_') || '%';
    END IF;

    SELECT count(*)::int INTO v_total
    FROM public.tbl_instructor_application a
    WHERE (v_status IS NULL OR a.status = v_status)
      AND (NOT v_search
           OR (v_like IS NOT NULL AND ((a.first_name || ' ' || a.last_name) ILIKE v_like ESCAPE '\'
                                       OR (a.last_name || ' ' || a.first_name) ILIKE v_like ESCAPE '\'))
           OR (p_q_email IS NOT NULL AND a.email = p_q_email)
           OR (p_q_phone IS NOT NULL AND a.phone = p_q_phone)
           OR (p_q_national_id_number IS NOT NULL AND a.national_id_number = p_q_national_id_number)
           OR (p_q_licence_number IS NOT NULL AND a.licence_number = p_q_licence_number));

    SELECT COALESCE(jsonb_agg(public.fnc_instructor_application_json(t.app_id) ORDER BY t.date_created DESC, t.app_id DESC), '[]'::jsonb)
    INTO v_items
    FROM (
        SELECT a.app_id, a.date_created
        FROM public.tbl_instructor_application a
        WHERE (v_status IS NULL OR a.status = v_status)
          AND (NOT v_search
               OR (v_like IS NOT NULL AND ((a.first_name || ' ' || a.last_name) ILIKE v_like ESCAPE '\'
                                           OR (a.last_name || ' ' || a.first_name) ILIKE v_like ESCAPE '\'))
               OR (p_q_email IS NOT NULL AND a.email = p_q_email)
               OR (p_q_phone IS NOT NULL AND a.phone = p_q_phone)
               OR (p_q_national_id_number IS NOT NULL AND a.national_id_number = p_q_national_id_number)
               OR (p_q_licence_number IS NOT NULL AND a.licence_number = p_q_licence_number))
        ORDER BY a.date_created DESC, a.app_id DESC
        LIMIT v_limit OFFSET v_offset
    ) t;
    RETURN jsonb_build_object('items', v_items, 'total', v_total, 'limit', COALESCE(v_limit, 0), 'offset', v_offset);
END;
$$ LANGUAGE plpgsql STABLE;
