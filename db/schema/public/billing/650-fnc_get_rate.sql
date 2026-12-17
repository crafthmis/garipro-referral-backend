-- The rate in force on a day: the row with the latest effective_from on or before p_on. NULL when none.
CREATE OR REPLACE FUNCTION public.fnc_get_rate(p_rate_key VARCHAR, p_on DATE)
RETURNS NUMERIC
LANGUAGE sql
STABLE
AS $$
    SELECT r.amount
    FROM public.tbl_rate r
    WHERE r.rate_key = p_rate_key AND r.effective_from <= COALESCE(p_on, CURRENT_DATE)
    ORDER BY r.effective_from DESC
    LIMIT 1;
$$;
