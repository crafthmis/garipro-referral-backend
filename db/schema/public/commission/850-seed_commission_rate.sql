-- Starting commission rates (R4), effective 2026-01-01, and the payout switch. Idempotent.
-- commission_instructor / commission_creator: net KES per paid purchase; wht_rate: percent; commission_hold_days: days.
INSERT INTO public.tbl_rate (rate_key, amount, effective_from) VALUES
    ('commission_instructor', 200.00, DATE '2026-01-01'),
    ('commission_creator',    100.00, DATE '2026-01-01'),
    ('wht_rate',                5.00, DATE '2026-01-01'),
    ('commission_hold_days',    7.00, DATE '2026-01-01')
ON CONFLICT (rate_key, effective_from) DO NOTHING;

INSERT INTO public.tbl_setting (setting_key, setting_value) VALUES ('payouts_paused', 'false')
ON CONFLICT (setting_key) DO NOTHING;
