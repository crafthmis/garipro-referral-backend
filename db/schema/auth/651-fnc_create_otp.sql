-- Stores a new code hash after the lock and hourly-send checks. Earlier open codes are invalidated.
-- Returns {ok, reason, wait_seconds}; reason is '' | 'locked' | 'hourly_limit' | 'user_not_found'.
CREATE OR REPLACE FUNCTION public.fnc_create_otp(
    p_usr_id INTEGER,
    p_code_hash TEXT,
    p_ttl_seconds INTEGER,
    p_max_sends_per_hour INTEGER
) RETURNS jsonb AS $$
DECLARE
    v_user public.tbl_user%ROWTYPE;
    v_sends INTEGER;
    v_oldest TIMESTAMP WITHOUT TIME ZONE;
BEGIN
    SELECT * INTO v_user FROM public.tbl_user WHERE usr_id = p_usr_id AND enabled FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('ok', false, 'reason', 'user_not_found', 'wait_seconds', 0);
    END IF;

    IF v_user.otp_locked_until IS NOT NULL AND v_user.otp_locked_until > CURRENT_TIMESTAMP THEN
        RETURN jsonb_build_object('ok', false, 'reason', 'locked',
            'wait_seconds', CEIL(EXTRACT(EPOCH FROM (v_user.otp_locked_until - CURRENT_TIMESTAMP)))::int);
    END IF;

    SELECT COUNT(*), MIN(date_created) INTO v_sends, v_oldest
    FROM public.tbl_otp
    WHERE usr_id = p_usr_id AND date_created > CURRENT_TIMESTAMP - INTERVAL '1 hour';

    IF v_sends >= p_max_sends_per_hour THEN
        RETURN jsonb_build_object('ok', false, 'reason', 'hourly_limit',
            'wait_seconds', GREATEST(1, CEIL(EXTRACT(EPOCH FROM (v_oldest + INTERVAL '1 hour' - CURRENT_TIMESTAMP)))::int));
    END IF;

    UPDATE public.tbl_otp
       SET invalidated_at = CURRENT_TIMESTAMP, last_updated = CURRENT_TIMESTAMP
     WHERE usr_id = p_usr_id AND used_at IS NULL AND invalidated_at IS NULL;

    INSERT INTO public.tbl_otp (usr_id, code_hash, expires_at, date_created, last_updated)
    VALUES (p_usr_id, p_code_hash, CURRENT_TIMESTAMP + make_interval(secs => p_ttl_seconds),
            CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);

    RETURN jsonb_build_object('ok', true, 'reason', '', 'wait_seconds', 0);
END;
$$ LANGUAGE plpgsql;
