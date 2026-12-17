-- Checks a code hash against the newest open code of the user. A wrong code counts an attempt;
-- the p_max_attempts-th wrong try invalidates the code and locks the user for p_lock_seconds.
-- Returns {valid, reason, attempts_left, wait_seconds}; reason is '' | 'invalid' | 'expired' | 'locked'.
-- Not-found, disabled and no-open-code all answer 'invalid' so the reply does not reveal accounts.
CREATE OR REPLACE FUNCTION public.fnc_verify_otp(
    p_usr_id INTEGER,
    p_code_hash TEXT,
    p_max_attempts INTEGER,
    p_lock_seconds INTEGER
) RETURNS jsonb AS $$
DECLARE
    v_user public.tbl_user%ROWTYPE;
    v_otp public.tbl_otp%ROWTYPE;
    v_attempts INTEGER;
BEGIN
    SELECT * INTO v_user FROM public.tbl_user WHERE usr_id = p_usr_id AND enabled FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('valid', false, 'reason', 'invalid', 'attempts_left', 0, 'wait_seconds', 0);
    END IF;

    IF v_user.otp_locked_until IS NOT NULL AND v_user.otp_locked_until > CURRENT_TIMESTAMP THEN
        RETURN jsonb_build_object('valid', false, 'reason', 'locked', 'attempts_left', 0,
            'wait_seconds', CEIL(EXTRACT(EPOCH FROM (v_user.otp_locked_until - CURRENT_TIMESTAMP)))::int);
    END IF;

    SELECT * INTO v_otp FROM public.tbl_otp
     WHERE usr_id = p_usr_id AND used_at IS NULL AND invalidated_at IS NULL
     ORDER BY otp_id DESC LIMIT 1 FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('valid', false, 'reason', 'invalid', 'attempts_left', 0, 'wait_seconds', 0);
    END IF;

    IF v_otp.expires_at <= CURRENT_TIMESTAMP THEN
        UPDATE public.tbl_otp SET invalidated_at = CURRENT_TIMESTAMP, last_updated = CURRENT_TIMESTAMP
         WHERE otp_id = v_otp.otp_id;
        RETURN jsonb_build_object('valid', false, 'reason', 'expired', 'attempts_left', 0, 'wait_seconds', 0);
    END IF;

    IF v_otp.code_hash = p_code_hash THEN
        UPDATE public.tbl_otp SET used_at = CURRENT_TIMESTAMP, last_updated = CURRENT_TIMESTAMP
         WHERE otp_id = v_otp.otp_id;
        RETURN jsonb_build_object('valid', true, 'reason', '', 'attempts_left', p_max_attempts - v_otp.attempts,
            'wait_seconds', 0);
    END IF;

    v_attempts := v_otp.attempts + 1;
    IF v_attempts >= p_max_attempts THEN
        UPDATE public.tbl_otp SET attempts = v_attempts, invalidated_at = CURRENT_TIMESTAMP,
               last_updated = CURRENT_TIMESTAMP WHERE otp_id = v_otp.otp_id;
        UPDATE public.tbl_user SET otp_locked_until = CURRENT_TIMESTAMP + make_interval(secs => p_lock_seconds),
               last_updated = CURRENT_TIMESTAMP WHERE usr_id = p_usr_id;
        RETURN jsonb_build_object('valid', false, 'reason', 'locked', 'attempts_left', 0, 'wait_seconds', p_lock_seconds);
    END IF;

    UPDATE public.tbl_otp SET attempts = v_attempts, last_updated = CURRENT_TIMESTAMP WHERE otp_id = v_otp.otp_id;
    RETURN jsonb_build_object('valid', false, 'reason', 'invalid', 'attempts_left', p_max_attempts - v_attempts,
        'wait_seconds', 0);
END;
$$ LANGUAGE plpgsql;
