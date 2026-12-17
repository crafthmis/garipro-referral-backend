-- Public student sign-up: creates an enabled user with role student and its tbl_user_role row.
-- p_email and p_phone arrive already encrypted (deterministic) from the Go db layer.
-- p_result = {"user_id": int}.
-- Errors: P0422 first_name_required, last_name_required, name_too_long, email_required, phone_required;
-- P0409 account_exists (the email or the phone already belongs to an account).
CREATE OR REPLACE PROCEDURE public.spo_student_register(
    IN p_first_name VARCHAR,
    IN p_last_name VARCHAR,
    IN p_email VARCHAR,
    IN p_phone VARCHAR,
    OUT p_result JSONB
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_first TEXT := btrim(COALESCE(p_first_name, ''));
    v_last TEXT := btrim(COALESCE(p_last_name, ''));
    v_id INTEGER;
BEGIN
    IF v_first = '' THEN RAISE EXCEPTION 'first_name_required' USING ERRCODE = 'P0422'; END IF;
    IF v_last = '' THEN RAISE EXCEPTION 'last_name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_first) > 100 OR length(v_last) > 100 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF COALESCE(p_email, '') = '' THEN RAISE EXCEPTION 'email_required' USING ERRCODE = 'P0422'; END IF;
    IF COALESCE(p_phone, '') = '' THEN RAISE EXCEPTION 'phone_required' USING ERRCODE = 'P0422'; END IF;

    IF EXISTS (SELECT 1 FROM public.tbl_user WHERE email = p_email OR phone = p_phone) THEN
        RAISE EXCEPTION 'account_exists' USING ERRCODE = 'P0409';
    END IF;

    BEGIN
        INSERT INTO public.tbl_user (first_name, last_name, email, phone, role, enabled, date_created, last_updated)
        VALUES (v_first, v_last, p_email, p_phone, 'student', TRUE, LOCALTIMESTAMP, LOCALTIMESTAMP)
        RETURNING usr_id INTO v_id;
    EXCEPTION WHEN unique_violation THEN
        RAISE EXCEPTION 'account_exists' USING ERRCODE = 'P0409';
    END;

    INSERT INTO public.tbl_user_role (usr_id, role_id)
    SELECT v_id, r.role_id FROM public.tbl_role r WHERE r.name = 'student'
    ON CONFLICT (usr_id, role_id) DO NOTHING;

    CALL public.spo_audit_log_write('student_register', v_id, 'user', v_id, jsonb_build_object('usr_id', v_id));

    p_result := jsonb_build_object('user_id', v_id);
END;
$$;
