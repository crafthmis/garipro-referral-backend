-- Starting rates (R2): student price KES 1000.00 per category, VAT included; VAT 16 percent. Idempotent.
INSERT INTO public.tbl_rate (rate_key, amount, effective_from) VALUES
    ('student_price', 1000.00, DATE '2026-01-01'),
    ('vat_rate',        16.00, DATE '2026-01-01')
ON CONFLICT (rate_key, effective_from) DO NOTHING;
