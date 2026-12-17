-- Creates an enabled user with a role and its tbl_user_role row. Used for content creators
-- (POST /api/staff/users) and by the approval of an instructor application. p_email and p_phone
-- arrive already encrypted (deterministic) from the Go db layer.
-- Errors: P0422 first_name_required, last_name_required, name_too_long, email_required,
-- phone_required, invalid_role (only content_creator and instructor); P0409 contact_taken with
-- DETAIL = email | phone (the account of another person already uses it).
CREATE OR REPLACE PROCEDURE public.spo_user_create_staff(
    IN p_first_name TEXT,
    IN p_last_name TEXT,
    IN p_email TEXT,
    IN p_phone TEXT,
    IN p_role TEXT,
    IN p_actor_id INTEGER,
    OUT p_usr_id INTEGER
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_first TEXT := btrim(COALESCE(p_first_name, ''));
    v_last TEXT := btrim(COALESCE(p_last_name, ''));
BEGIN
    IF v_first = '' THEN RAISE EXCEPTION 'first_name_required' USING ERRCODE = 'P0422'; END IF;
    IF v_last = '' THEN RAISE EXCEPTION 'last_name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_first) > 100 OR length(v_last) > 100 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF COALESCE(p_email, '') = '' THEN RAISE EXCEPTION 'email_required' USING ERRCODE = 'P0422'; END IF;
    IF COALESCE(p_phone, '') = '' THEN RAISE EXCEPTION 'phone_required' USING ERRCODE = 'P0422'; END IF;
    IF p_role IS NULL OR p_role NOT IN ('content_creator', 'instructor') THEN
        RAISE EXCEPTION 'invalid_role' USING ERRCODE = 'P0422';
    END IF;

    IF EXISTS (SELECT 1 FROM public.tbl_user WHERE email = p_email) THEN
        RAISE EXCEPTION 'contact_taken' USING ERRCODE = 'P0409', DETAIL = 'email';
    END IF;
    IF EXISTS (SELECT 1 FROM public.tbl_user WHERE phone = p_phone) THEN
        RAISE EXCEPTION 'contact_taken' USING ERRCODE = 'P0409', DETAIL = 'phone';
    END IF;

    BEGIN
        INSERT INTO public.tbl_user (first_name, last_name, email, phone, role, enabled, date_created, last_updated)
        VALUES (v_first, v_last, p_email, p_phone, p_role, TRUE, LOCALTIMESTAMP, LOCALTIMESTAMP)
        RETURNING usr_id INTO p_usr_id;
    EXCEPTION WHEN unique_violation THEN
        RAISE EXCEPTION 'contact_taken' USING ERRCODE = 'P0409', DETAIL = 'email';
    END;

    INSERT INTO public.tbl_user_role (usr_id, role_id)
    SELECT p_usr_id, r.role_id FROM public.tbl_role r WHERE r.name = p_role
    ON CONFLICT (usr_id, role_id) DO NOTHING;

    CALL public.spo_audit_log_write('user_create', p_actor_id, 'user', p_usr_id,
        jsonb_build_object('usr_id', p_usr_id, 'role', p_role));
END;
$$;
