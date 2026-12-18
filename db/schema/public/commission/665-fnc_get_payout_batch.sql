-- One batch with its payouts: {"batch": {...}, "payouts": [...]}, or SQL NULL when the batch does not exist.
CREATE OR REPLACE FUNCTION public.fnc_get_payout_batch(p_batch_id BIGINT)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'batch', jsonb_build_object(
            'batch_id', b.batch_id,
            'friday_date', to_char(b.friday_date, 'YYYY-MM-DD'),
            'status', b.status,
            'payout_count', b.payout_count,
            'held_back_count', b.held_back_count,
            'total_net', b.total_net,
            'total_gross', b.total_gross,
            'total_wht', b.total_wht,
            'wht_due_date', to_char(b.wht_due_date, 'YYYY-MM-DD'),
            'note', b.note),
        'payouts', COALESCE((
            SELECT jsonb_agg(jsonb_build_object(
                'payout_id', po.payout_id,
                'usr_id', po.usr_id,
                'first_name', u.first_name,
                'last_name', u.last_name,
                'mpesa_phone', po.mpesa_phone,
                'amount', po.amount,
                'gross_amount', po.gross_amount,
                'wht_amount', po.wht_amount,
                'status', po.status,
                'mpesa_reference', po.mpesa_reference,
                'failure_reason', po.failure_reason,
                'paid_at', to_char(po.paid_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) ORDER BY po.payout_id)
            FROM public.tbl_payout po
            JOIN public.tbl_user u ON u.usr_id = po.usr_id
            WHERE po.batch_id = b.batch_id), '[]'::jsonb))
    FROM public.tbl_payout_batch b
    WHERE b.batch_id = p_batch_id;
$$;
