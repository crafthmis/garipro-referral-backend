-- Sets a setting (insert or update). Audit action payout_pause (key and value only).
CREATE OR REPLACE PROCEDURE public.spo_setting_set(
    IN p_key VARCHAR,
    IN p_value VARCHAR,
    IN p_actor_id INTEGER
)
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO public.tbl_setting (setting_key, setting_value, date_created, last_updated)
    VALUES (p_key, p_value, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
    ON CONFLICT (setting_key) DO UPDATE
        SET setting_value = EXCLUDED.setting_value, last_updated = CURRENT_TIMESTAMP;

    CALL public.spo_audit_log_write('payout_pause', p_actor_id, 'setting', NULL,
        jsonb_build_object('key', p_key, 'value', p_value));
END;
$$;
