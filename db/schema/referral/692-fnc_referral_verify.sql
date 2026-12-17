-- Checks a link: the plain token (hashed here with SHA-256 and compared with the stored hash), then the ID type and number AND one of the contacts (the referral's
-- email OR its phone; the caller passes the one it was given, the other NULL). Answers a JSON object:
--   {result: 'invalid'}                          unknown, used, expired or revoked link
--   {result: 'locked'}                           the link is locked (five wrong tries)
--   {result: 'mismatch', attempts_left: n}       a wrong try (counted; the fifth locks the link and answers 'locked')
--   {result: 'ok', referral_id, first_name, email, phone, id_type, national_id_number}
-- ID alone or contact alone is a wrong try. This function WRITES (the attempt counter must survive the
-- refusal), so it does not raise for a mismatch. email, phone and national_id_number leave as
-- ciphertext (the Go db layer decrypts them by name).
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- The earlier version took the token hash (p_token_hash) and has the same argument types as this one, so
-- it cannot be replaced in place: drop it, and only it (matched by its parameter name), before creating.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_proc p
               WHERE p.pronamespace = 'public'::regnamespace AND p.proname = 'fnc_referral_verify'
                 AND p.proargnames[1] = 'p_token_hash') THEN
        DROP FUNCTION public.fnc_referral_verify(TEXT, TEXT, TEXT, TEXT, TEXT);
    END IF;
END $$;

CREATE OR REPLACE FUNCTION public.fnc_referral_verify(
    p_token TEXT,
    p_email TEXT,
    p_phone TEXT,
    p_id_type_code TEXT,
    p_national_id_number TEXT
) RETURNS jsonb AS $$
DECLARE
    r public.tbl_instructor_referral%ROWTYPE;
    v_type_id INTEGER;
    v_type_code TEXT;
    v_contact_ok BOOLEAN;
    v_id_ok BOOLEAN;
    v_attempts INTEGER;
BEGIN
    SELECT * INTO r FROM public.tbl_instructor_referral WHERE token_hash = encode(digest(COALESCE(p_token, ''), 'sha256'), 'hex') FOR UPDATE;
    IF NOT FOUND THEN RETURN jsonb_build_object('result', 'invalid'); END IF;
    IF r.status = 'locked' THEN RETURN jsonb_build_object('result', 'locked', 'attempts_left', 0); END IF;
    IF r.status <> 'open' OR r.expires_at <= LOCALTIMESTAMP THEN RETURN jsonb_build_object('result', 'invalid'); END IF;

    SELECT l.lov_id, l.code INTO v_type_id, v_type_code
    FROM public.tbl_core_lov l WHERE l.lov_id = r.id_type_id;
    v_contact_ok := (p_email IS NOT NULL AND r.email IS NOT NULL AND r.email = p_email)
                 OR (p_phone IS NOT NULL AND r.phone IS NOT NULL AND r.phone = p_phone);
    v_id_ok := p_id_type_code IS NOT NULL AND p_id_type_code = v_type_code
               AND p_national_id_number IS NOT NULL AND p_national_id_number = r.national_id_number;

    IF v_contact_ok AND v_id_ok THEN
        RETURN jsonb_build_object('result', 'ok', 'referral_id', r.referral_id, 'first_name', r.first_name,
            'email', r.email, 'phone', r.phone, 'id_type', v_type_code, 'national_id_number', r.national_id_number);
    END IF;

    v_attempts := r.attempts + 1;
    IF v_attempts >= 5 THEN
        UPDATE public.tbl_instructor_referral SET attempts = v_attempts, status = 'locked', last_updated = CURRENT_TIMESTAMP
         WHERE referral_id = r.referral_id;
        RETURN jsonb_build_object('result', 'locked', 'attempts_left', 0);
    END IF;
    UPDATE public.tbl_instructor_referral SET attempts = v_attempts, last_updated = CURRENT_TIMESTAMP WHERE referral_id = r.referral_id;
    RETURN jsonb_build_object('result', 'mismatch', 'attempts_left', 5 - v_attempts);
END;
$$ LANGUAGE plpgsql;
