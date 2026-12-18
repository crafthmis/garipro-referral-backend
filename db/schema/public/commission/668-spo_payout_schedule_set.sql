-- Sets the payout schedule. p_period must be weekly, fortnightly or monthly; p_weekday 1 to 7 and p_month_day 1 to 28
-- (NULL keeps the stored value). Checked in that order; nothing is written when a value is invalid.
-- p_result = {ok: true} or {ok: false, reason: period_invalid|weekday_invalid|month_day_invalid}.
-- Audit action payout_schedule_set (the values only).
CREATE OR REPLACE PROCEDURE public.spo_payout_schedule_set(
    IN p_period VARCHAR,
    IN p_weekday INTEGER,
    IN p_month_day INTEGER,
    IN p_actor_id INTEGER,
    OUT p_result jsonb
)
LANGUAGE plpgsql
AS $$
BEGIN
    IF p_period IS NULL OR p_period NOT IN ('weekly', 'fortnightly', 'monthly') THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'period_invalid');
        RETURN;
    END IF;
    IF p_weekday IS NOT NULL AND p_weekday NOT BETWEEN 1 AND 7 THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'weekday_invalid');
        RETURN;
    END IF;
    IF p_month_day IS NOT NULL AND p_month_day NOT BETWEEN 1 AND 28 THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'month_day_invalid');
        RETURN;
    END IF;

    INSERT INTO public.tbl_setting (setting_key, setting_value, date_created, last_updated)
    VALUES ('payout_period', p_period, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
    ON CONFLICT (setting_key) DO UPDATE
        SET setting_value = EXCLUDED.setting_value, last_updated = CURRENT_TIMESTAMP;
    IF p_weekday IS NOT NULL THEN
        INSERT INTO public.tbl_setting (setting_key, setting_value, date_created, last_updated)
        VALUES ('payout_weekday', p_weekday::text, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
        ON CONFLICT (setting_key) DO UPDATE
            SET setting_value = EXCLUDED.setting_value, last_updated = CURRENT_TIMESTAMP;
    END IF;
    IF p_month_day IS NOT NULL THEN
        INSERT INTO public.tbl_setting (setting_key, setting_value, date_created, last_updated)
        VALUES ('payout_month_day', p_month_day::text, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
        ON CONFLICT (setting_key) DO UPDATE
            SET setting_value = EXCLUDED.setting_value, last_updated = CURRENT_TIMESTAMP;
    END IF;

    CALL public.spo_audit_log_write('payout_schedule_set', p_actor_id, 'setting', NULL,
        jsonb_build_object('period', p_period, 'weekday', public.fnc_get_setting('payout_weekday'),
                           'month_day', public.fnc_get_setting('payout_month_day')));
    p_result := jsonb_build_object('ok', true);
END;
$$;
