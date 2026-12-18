-- Payout batches, newest Friday first. p_limit NULL or 0 means no limit; p_offset NULL means 0.
-- Returns {"batches": [...], "count": n}, count before paging.
CREATE OR REPLACE FUNCTION public.fnc_get_payout_batches(p_limit INTEGER, p_offset INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'batches', COALESCE((
            SELECT jsonb_agg(x.j ORDER BY x.friday_date DESC, x.batch_id DESC)
            FROM (
                SELECT b.batch_id, b.friday_date, jsonb_build_object(
                    'batch_id', b.batch_id,
                    'friday_date', to_char(b.friday_date, 'YYYY-MM-DD'),
                    'status', b.status,
                    'payout_count', b.payout_count,
                    'held_back_count', b.held_back_count,
                    'total_net', b.total_net,
                    'total_gross', b.total_gross,
                    'total_wht', b.total_wht,
                    'wht_due_date', to_char(b.wht_due_date, 'YYYY-MM-DD'),
                    'note', b.note) AS j
                FROM public.tbl_payout_batch b
                ORDER BY b.friday_date DESC, b.batch_id DESC
                LIMIT NULLIF(COALESCE(p_limit, 0), 0) OFFSET GREATEST(COALESCE(p_offset, 0), 0)
            ) x), '[]'::jsonb),
        'count', (SELECT count(*) FROM public.tbl_payout_batch));
$$;
