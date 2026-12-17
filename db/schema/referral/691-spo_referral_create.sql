-- Creates a referral and returns its id, its expiry (text, YYYY-MM-DD"T"HH24:MI:SS"Z"), whether an
-- earlier open referral for the same ID number was revoked (p_replaced; that is also how a link is
-- resent) and the one-time link token (p_token). The token is generated HERE: 32 random bytes
-- (pgcrypto gen_random_bytes), base64url without padding = 43 characters of A-Z a-z 0-9 - _. Only its
-- SHA-256 (hex) is stored (token_hash); the plain token is returned ONCE through p_token, goes only into
-- the email/SMS link and is never returned by any API response or logged. p_national_id_number, p_email
-- and p_phone arrive as deterministic ciphertext.
-- The link lasts 7 days. An instructor referrer may hold 20 open referrals at once (staff: no limit);
-- the one being replaced does not count.
-- Errors: P0422 invalid_id_type, contact_required, first_name_too_long; P0409 already_instructor (the ID
-- number already belongs to an instructor; no name is given); P0429 referral_limit.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE OR REPLACE PROCEDURE public.spo_referral_create(
    IN p_referrer_id INTEGER,
    IN p_id_type_code TEXT,
    IN p_national_id_number TEXT,
    IN p_email TEXT,
    IN p_phone TEXT,
    IN p_first_name TEXT,
    OUT p_referral_id INTEGER,
    OUT p_expires_at TEXT,
    OUT p_replaced BOOLEAN,
    OUT p_token TEXT
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_type_id INTEGER;
    v_role TEXT;
    v_first TEXT := NULLIF(btrim(COALESCE(p_first_name, '')), '');
    v_expires TIMESTAMP WITHOUT TIME ZONE := LOCALTIMESTAMP + INTERVAL '7 days';
    v_count INTEGER;
    v_old INTEGER;
    v_hash TEXT;
BEGIN
    SELECT l.lov_id INTO v_type_id
    FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
    WHERE t.name = 'identification_documents' AND l.code = p_id_type_code AND l.enabled;
    IF NOT FOUND THEN RAISE EXCEPTION 'invalid_id_type' USING ERRCODE = 'P0422'; END IF;
    IF COALESCE(p_national_id_number, '') = '' THEN RAISE EXCEPTION 'national_id_required' USING ERRCODE = 'P0422'; END IF;
    IF COALESCE(p_email, '') = '' AND COALESCE(p_phone, '') = '' THEN RAISE EXCEPTION 'contact_required' USING ERRCODE = 'P0422'; END IF;
    IF v_first IS NOT NULL AND length(v_first) > 100 THEN RAISE EXCEPTION 'first_name_too_long' USING ERRCODE = 'P0422'; END IF;

    -- Serialise referrals of the same ID number and of the same referrer.
    PERFORM pg_advisory_xact_lock(hashtext('referral-id:' || p_national_id_number));
    PERFORM pg_advisory_xact_lock(hashtext('referral-referrer:' || p_referrer_id::text));

    IF EXISTS (SELECT 1 FROM public.tbl_instructor_profile WHERE national_id_number = p_national_id_number) THEN
        RAISE EXCEPTION 'already_instructor' USING ERRCODE = 'P0409';
    END IF;

    SELECT role INTO v_role FROM public.tbl_user WHERE usr_id = p_referrer_id;
    IF v_role = 'instructor' THEN
        SELECT count(*)::int INTO v_count
        FROM public.tbl_instructor_referral
        WHERE referrer_usr_id = p_referrer_id AND status = 'open' AND expires_at > LOCALTIMESTAMP
          AND national_id_number <> p_national_id_number;
        IF v_count >= 20 THEN RAISE EXCEPTION 'referral_limit' USING ERRCODE = 'P0429'; END IF;
    END IF;

    UPDATE public.tbl_instructor_referral
       SET status = 'revoked', revoked_by = p_referrer_id, revoked_at = LOCALTIMESTAMP, last_updated = CURRENT_TIMESTAMP
     WHERE national_id_number = p_national_id_number AND status = 'open'
    RETURNING referral_id INTO v_old;
    p_replaced := v_old IS NOT NULL;

    p_token := translate(rtrim(encode(gen_random_bytes(32), 'base64'), '='), '+/', '-_');
    v_hash := encode(digest(p_token, 'sha256'), 'hex');

    INSERT INTO public.tbl_instructor_referral
        (token_hash, referrer_usr_id, id_type_id, national_id_number, email, phone, first_name, status, attempts,
         expires_at, date_created, last_updated)
    VALUES (v_hash, p_referrer_id, v_type_id, p_national_id_number, NULLIF(p_email, ''), NULLIF(p_phone, ''), v_first,
            'open', 0, v_expires, LOCALTIMESTAMP, LOCALTIMESTAMP)
    RETURNING referral_id INTO p_referral_id;
    p_expires_at := to_char(v_expires, 'YYYY-MM-DD"T"HH24:MI:SS"Z"');

    CALL public.spo_audit_log_write('referral_create', p_referrer_id, 'referral', p_referral_id,
        jsonb_build_object('referral_id', p_referral_id, 'replaced', p_replaced));
END;
$$;

-- The earlier version took the token hash from the caller (p_token_hash). It is gone: the token is made here.
DROP PROCEDURE IF EXISTS public.spo_referral_create(INTEGER, TEXT, TEXT, TEXT, TEXT, TEXT, TEXT);
