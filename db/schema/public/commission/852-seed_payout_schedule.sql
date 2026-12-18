-- Payout schedule settings (weekly on Friday, the old behaviour). Idempotent.
-- payout_period: weekly | fortnightly | monthly. payout_weekday: 1 (Monday) to 7 (Sunday). payout_month_day: 1 to 28.
INSERT INTO public.tbl_setting (setting_key, setting_value) VALUES
    ('payout_period', 'weekly'),
    ('payout_weekday', '5'),
    ('payout_month_day', '1')
ON CONFLICT (setting_key) DO NOTHING;
