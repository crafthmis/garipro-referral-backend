-- The list for the iTax withholding return of one batch: {"schedule": [{usr_id, kra_pin, gross_amount, wht_amount,
-- net_amount}], "wht_due_date": "YYYY-MM-DD"}, failed payouts left out; SQL NULL when the batch does not exist.
CREATE OR REPLACE FUNCTION public.fnc_get_payout_wht_schedule(p_batch_id BIGINT)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'schedule', COALESCE((
            SELECT jsonb_agg(jsonb_build_object(
                'usr_id', po.usr_id,
                'kra_pin', d.kra_pin,
                'gross_amount', po.gross_amount,
                'wht_amount', po.wht_amount,
                'net_amount', po.amount) ORDER BY po.usr_id)
            FROM public.tbl_payout po
            LEFT JOIN public.tbl_payout_detail d ON d.usr_id = po.usr_id
            WHERE po.batch_id = b.batch_id AND po.status <> 'failed'), '[]'::jsonb),
        'wht_due_date', to_char(b.wht_due_date, 'YYYY-MM-DD'))
    FROM public.tbl_payout_batch b
    WHERE b.batch_id = p_batch_id;
$$;
