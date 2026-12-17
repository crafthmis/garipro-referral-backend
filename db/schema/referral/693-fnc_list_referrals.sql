-- One referral as JSON (the Referral object of docs/instructor_api.md without masking: email and phone
-- leave as ciphertext and the Go layer decrypts and masks them; the ID number and the token hash are
-- never part of it). status is computed: an open referral past expires_at is 'expired'. NULL when none.
CREATE OR REPLACE FUNCTION public.fnc_referral_json(p_referral_id INTEGER)
RETURNS jsonb AS $$
    SELECT jsonb_build_object(
        'referral_id', r.referral_id,
        'status', CASE WHEN r.status = 'open' AND r.expires_at <= LOCALTIMESTAMP THEN 'expired' ELSE r.status END,
        'id_type', l.code,
        'id_type_name', l.name,
        'email', r.email,
        'phone', r.phone,
        'first_name', r.first_name,
        'referrer_usr_id', r.referrer_usr_id,
        'referrer_name', NULLIF(btrim(u.first_name || ' ' || u.last_name), ''),
        'expires_at', to_char(r.expires_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'used_at', to_char(r.used_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'application_id', r.application_id,
        'date_created', to_char(r.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
    FROM public.tbl_instructor_referral r
    JOIN public.tbl_core_lov l ON l.lov_id = r.id_type_id
    LEFT JOIN public.tbl_user u ON u.usr_id = r.referrer_usr_id
    WHERE r.referral_id = p_referral_id;
$$ LANGUAGE sql STABLE;

-- One referral as a JSON array of 0 or 1 element (see fnc_referral_json).
CREATE OR REPLACE FUNCTION public.fnc_get_referral(p_referral_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(public.fnc_referral_json(r.referral_id)), '[]'::jsonb)
    FROM public.tbl_instructor_referral r WHERE r.referral_id = p_referral_id;
$$ LANGUAGE sql STABLE;

-- Referrals newest first: {items, total, limit, offset}. p_referrer_id NOT NULL limits the list to that
-- referrer (the instructor's own list; NULL = all, for staff). p_status NULL or '' = all, else open |
-- used | expired | revoked | locked (P0422 invalid_status; open means not yet expired). Search: p_q is a
-- substring of the referred first name or the referrer's name; p_q_email, p_q_phone and
-- p_q_national_id_number are EXACT matches and arrive as ciphertext (NULL = not tried).
CREATE OR REPLACE FUNCTION public.fnc_list_referrals(
    p_referrer_id INTEGER,
    p_status TEXT,
    p_q TEXT,
    p_q_email TEXT,
    p_q_phone TEXT,
    p_q_national_id_number TEXT,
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
    IF v_status IS NOT NULL AND v_status NOT IN ('open', 'used', 'expired', 'revoked', 'locked') THEN
        RAISE EXCEPTION 'invalid_status' USING ERRCODE = 'P0422';
    END IF;
    v_search := v_q IS NOT NULL OR p_q_email IS NOT NULL OR p_q_phone IS NOT NULL OR p_q_national_id_number IS NOT NULL;
    IF v_q IS NOT NULL THEN
        v_like := '%' || replace(replace(replace(v_q, '\', '\\'), '%', '\%'), '_', '\_') || '%';
    END IF;

    SELECT count(*)::int INTO v_total
    FROM public.tbl_instructor_referral r LEFT JOIN public.tbl_user u ON u.usr_id = r.referrer_usr_id
    WHERE (p_referrer_id IS NULL OR r.referrer_usr_id = p_referrer_id)
      AND (v_status IS NULL
           OR (v_status = 'open' AND r.status = 'open' AND r.expires_at > LOCALTIMESTAMP)
           OR (v_status = 'expired' AND r.status = 'open' AND r.expires_at <= LOCALTIMESTAMP)
           OR (v_status NOT IN ('open', 'expired') AND r.status = v_status))
      AND (NOT v_search
           OR (v_like IS NOT NULL AND (COALESCE(r.first_name, '') ILIKE v_like ESCAPE '\'
                                       OR (u.first_name || ' ' || u.last_name) ILIKE v_like ESCAPE '\'
                                       OR (u.last_name || ' ' || u.first_name) ILIKE v_like ESCAPE '\'))
           OR (p_q_email IS NOT NULL AND r.email = p_q_email)
           OR (p_q_phone IS NOT NULL AND r.phone = p_q_phone)
           OR (p_q_national_id_number IS NOT NULL AND r.national_id_number = p_q_national_id_number));

    SELECT COALESCE(jsonb_agg(public.fnc_referral_json(t.referral_id) ORDER BY t.date_created DESC, t.referral_id DESC), '[]'::jsonb)
    INTO v_items
    FROM (
        SELECT r.referral_id, r.date_created
        FROM public.tbl_instructor_referral r LEFT JOIN public.tbl_user u ON u.usr_id = r.referrer_usr_id
        WHERE (p_referrer_id IS NULL OR r.referrer_usr_id = p_referrer_id)
          AND (v_status IS NULL
               OR (v_status = 'open' AND r.status = 'open' AND r.expires_at > LOCALTIMESTAMP)
               OR (v_status = 'expired' AND r.status = 'open' AND r.expires_at <= LOCALTIMESTAMP)
               OR (v_status NOT IN ('open', 'expired') AND r.status = v_status))
          AND (NOT v_search
               OR (v_like IS NOT NULL AND (COALESCE(r.first_name, '') ILIKE v_like ESCAPE '\'
                                           OR (u.first_name || ' ' || u.last_name) ILIKE v_like ESCAPE '\'
                                           OR (u.last_name || ' ' || u.first_name) ILIKE v_like ESCAPE '\'))
               OR (p_q_email IS NOT NULL AND r.email = p_q_email)
               OR (p_q_phone IS NOT NULL AND r.phone = p_q_phone)
               OR (p_q_national_id_number IS NOT NULL AND r.national_id_number = p_q_national_id_number))
        ORDER BY r.date_created DESC, r.referral_id DESC
        LIMIT v_limit OFFSET v_offset
    ) t;
    RETURN jsonb_build_object('items', v_items, 'total', v_total, 'limit', COALESCE(v_limit, 0), 'offset', v_offset);
END;
$$ LANGUAGE plpgsql STABLE;
