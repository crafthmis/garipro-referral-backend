-- Every commission for staff, newest first. NULL or empty p_status and NULL p_usr_id mean no filter; p_limit NULL or 0
-- means no limit; p_offset NULL means 0. Returns {"commissions": [...], "count": n}, count before paging.
CREATE OR REPLACE FUNCTION public.fnc_get_commissions(
    p_status VARCHAR, p_usr_id INTEGER, p_limit INTEGER, p_offset INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'commissions', COALESCE((
            SELECT jsonb_agg(x.j ORDER BY x.date_created DESC, x.commission_id DESC)
            FROM (
                SELECT c.commission_id, c.date_created, jsonb_build_object(
                    'commission_id', c.commission_id,
                    'purchase_id', c.purchase_id,
                    'usr_id', c.usr_id,
                    'kind', c.kind,
                    'earner_role', c.earner_role,
                    'gross_amount', c.gross_amount,
                    'wht_amount', c.wht_amount,
                    'net_amount', c.net_amount,
                    'wht_rate', c.wht_rate,
                    'status', c.status,
                    'hold_until', to_char(c.hold_until, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                    'payout_id', c.payout_id,
                    'paid_at', to_char(c.paid_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                    'date_created', to_char(c.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) AS j
                FROM public.tbl_commission c
                WHERE (COALESCE(p_status, '') = '' OR c.status = p_status)
                  AND (p_usr_id IS NULL OR c.usr_id = p_usr_id)
                ORDER BY c.date_created DESC, c.commission_id DESC
                LIMIT NULLIF(COALESCE(p_limit, 0), 0) OFFSET GREATEST(COALESCE(p_offset, 0), 0)
            ) x), '[]'::jsonb),
        'count', (SELECT count(*) FROM public.tbl_commission c
                   WHERE (COALESCE(p_status, '') = '' OR c.status = p_status)
                     AND (p_usr_id IS NULL OR c.usr_id = p_usr_id)));
$$;
