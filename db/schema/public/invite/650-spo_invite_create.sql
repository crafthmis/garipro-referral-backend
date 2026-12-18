-- Creates an invite (R3). The student phone arrives as deterministic ciphertext, the code as its SHA-256 hex hash.
-- Reasons are returned, not raised. p_result = {ok, reason, invite_id, expires_at}; reason is one of not_eligible
-- (instructor profile not active or its school not verified), category_invalid (not an enabled licence_categories
-- value), self_invite, already_owned (the account with that phone holds a pending or paid purchase of the category),
-- invite_exists (another active unexpired invite for the phone and category), daily_limit (invites created today,
-- Nairobi time, reached p_daily_max).
CREATE OR REPLACE PROCEDURE public.spo_invite_create(
    IN p_instructor_usr_id INTEGER,
    IN p_student_name VARCHAR,
    IN p_student_phone VARCHAR,
    IN p_category_code VARCHAR,
    IN p_code_hash VARCHAR,
    IN p_expiry_days INTEGER,
    IN p_daily_max INTEGER,
    OUT p_result JSONB
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_school INTEGER;
    v_own_phone VARCHAR;
    v_days INTEGER := CASE WHEN COALESCE(p_expiry_days, 0) > 0 THEN p_expiry_days ELSE 7 END;
    v_max INTEGER := CASE WHEN COALESCE(p_daily_max, 0) > 0 THEN p_daily_max ELSE 30 END;
    v_day_start TIMESTAMPTZ := (date_trunc('day', now() AT TIME ZONE 'Africa/Nairobi')) AT TIME ZONE 'Africa/Nairobi';
    v_today INTEGER;
    v_expires TIMESTAMP;
    v_id INTEGER;
BEGIN
    SELECT i.school_id INTO v_school
      FROM public.tbl_instructor_profile i
      JOIN public.tbl_school_registry s ON s.school_id = i.school_id
     WHERE i.usr_id = p_instructor_usr_id AND i.status = 'active' AND s.status = 'verified'
     ORDER BY i.ins_id LIMIT 1;
    IF v_school IS NULL THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'not_eligible');
        RETURN;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
        WHERE t.name = 'licence_categories' AND l.code = p_category_code AND l.enabled) THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'category_invalid');
        RETURN;
    END IF;

    SELECT phone INTO v_own_phone FROM public.tbl_user WHERE usr_id = p_instructor_usr_id;
    IF v_own_phone = p_student_phone THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'self_invite');
        RETURN;
    END IF;

    PERFORM pg_advisory_xact_lock(hashtext('invite:' || p_student_phone || ':' || p_category_code));

    IF EXISTS (SELECT 1 FROM public.tbl_purchase p JOIN public.tbl_user u ON u.usr_id = p.user_id
               WHERE u.phone = p_student_phone AND p.category_code = p_category_code
                 AND p.status IN ('pending', 'paid')) THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'already_owned');
        RETURN;
    END IF;

    IF EXISTS (SELECT 1 FROM public.tbl_student_invite
               WHERE student_phone = p_student_phone AND category_code = p_category_code
                 AND status = 'active' AND expires_at > LOCALTIMESTAMP) THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'invite_exists');
        RETURN;
    END IF;

    SELECT count(*) INTO v_today FROM public.tbl_student_invite
     WHERE instructor_usr_id = p_instructor_usr_id AND date_created::timestamptz >= v_day_start;
    IF v_today >= v_max THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'daily_limit');
        RETURN;
    END IF;

    v_expires := LOCALTIMESTAMP + make_interval(days => v_days);
    INSERT INTO public.tbl_student_invite (code_hash, instructor_usr_id, school_id, student_name, student_phone,
        category_code, status, expires_at, date_created, last_updated)
    VALUES (p_code_hash, p_instructor_usr_id, v_school, btrim(p_student_name), p_student_phone,
        p_category_code, 'active', v_expires, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
    RETURNING invite_id INTO v_id;

    CALL public.spo_audit_log_write('invite_create', p_instructor_usr_id, 'invite', v_id,
        jsonb_build_object('invite_id', v_id, 'school_id', v_school));

    p_result := jsonb_build_object('ok', true, 'invite_id', v_id,
        'expires_at', to_char(v_expires, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
END;
$$;
