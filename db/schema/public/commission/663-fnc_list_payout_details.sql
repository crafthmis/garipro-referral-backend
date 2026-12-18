-- Payout details of every earner for staff, by user id. p_limit NULL or 0 means no limit; p_offset NULL means 0.
-- Returns {"payout_details": [...], "count": n}, count before paging.
CREATE OR REPLACE FUNCTION public.fnc_list_payout_details(p_limit INTEGER, p_offset INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'payout_details', COALESCE((
            SELECT jsonb_agg(x.j ORDER BY x.usr_id)
            FROM (
                SELECT d.usr_id, jsonb_build_object(
                    'usr_id', d.usr_id,
                    'first_name', u.first_name,
                    'last_name', u.last_name,
                    'mpesa_phone', d.mpesa_phone,
                    'kra_pin', d.kra_pin,
                    'verified', d.verified,
                    'payout_hold_until', to_char(d.payout_hold_until, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) AS j
                FROM public.tbl_payout_detail d
                JOIN public.tbl_user u ON u.usr_id = d.usr_id
                ORDER BY d.usr_id
                LIMIT NULLIF(COALESCE(p_limit, 0), 0) OFFSET GREATEST(COALESCE(p_offset, 0), 0)
            ) x), '[]'::jsonb),
        'count', (SELECT count(*) FROM public.tbl_payout_detail));
$$;
