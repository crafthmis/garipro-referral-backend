-- Revokes an open referral (staff). A referral that is used, revoked, locked or past its expiry is
-- not open. Errors: P0404 referral_not_found; P0409 referral_not_open.
CREATE OR REPLACE PROCEDURE public.spo_referral_revoke(
    IN p_referral_id INTEGER,
    IN p_actor_id INTEGER
)
LANGUAGE plpgsql
AS $$
DECLARE
    r public.tbl_instructor_referral%ROWTYPE;
BEGIN
    SELECT * INTO r FROM public.tbl_instructor_referral WHERE referral_id = p_referral_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'referral_not_found' USING ERRCODE = 'P0404'; END IF;
    IF r.status <> 'open' OR r.expires_at <= LOCALTIMESTAMP THEN RAISE EXCEPTION 'referral_not_open' USING ERRCODE = 'P0409'; END IF;
    UPDATE public.tbl_instructor_referral
       SET status = 'revoked', revoked_by = p_actor_id, revoked_at = LOCALTIMESTAMP, last_updated = CURRENT_TIMESTAMP
     WHERE referral_id = p_referral_id;
    CALL public.spo_audit_log_write('referral_revoke', p_actor_id, 'referral', p_referral_id, jsonb_build_object('referral_id', p_referral_id));
END;
$$;
