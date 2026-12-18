-- The payout schedule and the next run date counted from p_today (the Nairobi date).
-- next_run_date = the first date D >= p_today (searched 70 days ahead) with no batch row for D (friday_date is the
-- run date) that matches the period: weekly, isodow(D) = weekday; fortnightly, the same and D >= the latest batch
-- date + 14 days (no batch yet: no extra condition); monthly, the day of the month of D = month_day.
-- Missing or invalid stored values fall back to weekly, 5, 1. next_run_date is null when nothing is found.
CREATE OR REPLACE FUNCTION public.fnc_get_payout_schedule(p_today DATE)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
AS $$
DECLARE
    v_period VARCHAR := COALESCE(public.fnc_get_setting('payout_period'), '');
    v_weekday_raw VARCHAR := COALESCE(public.fnc_get_setting('payout_weekday'), '');
    v_day_raw VARCHAR := COALESCE(public.fnc_get_setting('payout_month_day'), '');
    v_weekday INTEGER := 5;
    v_month_day INTEGER := 1;
    v_latest DATE;
    v_next DATE;
BEGIN
    IF v_period NOT IN ('weekly', 'fortnightly', 'monthly') THEN
        v_period := 'weekly';
    END IF;
    IF v_weekday_raw ~ '^[1-7]$' THEN
        v_weekday := v_weekday_raw::INTEGER;
    END IF;
    IF v_day_raw ~ '^[0-9]{1,2}$' AND v_day_raw::INTEGER BETWEEN 1 AND 28 THEN
        v_month_day := v_day_raw::INTEGER;
    END IF;

    SELECT max(friday_date) INTO v_latest FROM public.tbl_payout_batch;

    SELECT d::date INTO v_next
      FROM generate_series(p_today::timestamp, (p_today + 70)::timestamp, interval '1 day') AS g(d)
     WHERE NOT EXISTS (SELECT 1 FROM public.tbl_payout_batch b WHERE b.friday_date = g.d::date)
       AND CASE v_period
             WHEN 'weekly' THEN extract(isodow FROM g.d) = v_weekday
             WHEN 'fortnightly' THEN extract(isodow FROM g.d) = v_weekday
                  AND (v_latest IS NULL OR g.d::date >= v_latest + 14)
             ELSE extract(day FROM g.d) = v_month_day
           END
     ORDER BY g.d
     LIMIT 1;

    RETURN jsonb_build_object('period', v_period, 'weekday', v_weekday, 'month_day', v_month_day,
        'next_run_date', to_char(v_next, 'YYYY-MM-DD'));
END;
$$;
