-- Function: public.fnc_get_reconcilable_mpesa_payments
-- Payments the reconciler should repair, as a JSONB array: 'completed' but not yet fulfilled (delivery failed after
-- the payment was recorded). Pending rows are never listed: the gateway has no status lookup, so a person settles them
-- (spo_resolve_mpesa_payment) and the stuck watcher reports them. Rows touched inside the grace window are skipped so
-- the reconciler never races the request still delivering.

CREATE OR REPLACE FUNCTION public.fnc_get_reconcilable_mpesa_payments(
    p_grace_seconds INTEGER,
    p_limit         INTEGER
)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    RETURN COALESCE((
        SELECT jsonb_agg(
            jsonb_build_object(
                'payment_id',           p.payment_id,
                'checkout_request_id',  p.checkout_request_id,
                'user_id',              p.user_id,
                'phone_number',         p.phone_number,
                'purchase_id',          p.purchase_id,
                'purpose',              p.purpose,
                'amount_kes',           p.amount_kes,
                'status',               p.status,
                'mpesa_receipt_number', p.mpesa_receipt_number,
                'fulfilled',            FALSE,
                'initiated_at',         to_char(p.initiated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                'completed_at',         to_char(p.completed_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                'date_created',         to_char(p.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                'last_updated',         to_char(p.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
            ) ORDER BY p.initiated_at ASC
        )
        FROM (
            SELECT *
            FROM public.tbl_mpesa_payment
            WHERE status = 'completed'
              AND fulfilled_at IS NULL
              AND last_updated < CURRENT_TIMESTAMP - make_interval(secs => p_grace_seconds)
            ORDER BY initiated_at ASC
            LIMIT p_limit
        ) p
    ), '[]'::jsonb);
END;
$$;
