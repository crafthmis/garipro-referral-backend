-- Function: public.fnc_get_stuck_mpesa_payments
-- Payments that need a person, oldest first, as a JSON array (at most p_limit, max 200):
--   payment_pending      'pending' longer than p_after_seconds (the gateway never answered);
--   payment_unfulfilled  'completed' but not delivered for longer than p_after_seconds.
-- phone_number is returned as stored (encrypted); Go decrypts and masks it.

CREATE OR REPLACE FUNCTION public.fnc_get_stuck_mpesa_payments(
    p_after_seconds INTEGER DEFAULT 900,
    p_limit         INTEGER DEFAULT 200
)
RETURNS jsonb
LANGUAGE sql
STABLE
AS $$
    SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY r.since, r.payment_id), '[]'::jsonb)
    FROM (
        SELECT
            p.payment_id,
            CASE WHEN p.status = 'pending' THEN 'payment_pending' ELSE 'payment_unfulfilled' END AS kind,
            p.user_id, p.phone_number, p.purchase_id, p.purpose, p.amount_kes, p.status, p.mpesa_receipt_number,
            (EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - COALESCE(CASE WHEN p.status = 'pending' THEN p.initiated_at ELSE p.completed_at END, p.initiated_at))) / 60)::INTEGER AS minutes_stuck,
            COALESCE(CASE WHEN p.status = 'pending' THEN p.initiated_at ELSE p.completed_at END, p.initiated_at) AS since,
            to_char(p.initiated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS initiated_at,
            to_char(p.completed_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS completed_at
        FROM public.tbl_mpesa_payment p
        WHERE (p.status = 'pending'
               AND p.initiated_at < CURRENT_TIMESTAMP - make_interval(secs => GREATEST(COALESCE(p_after_seconds, 900), 1)))
           OR (p.status = 'completed' AND p.fulfilled_at IS NULL
               AND COALESCE(p.completed_at, p.initiated_at) < CURRENT_TIMESTAMP - make_interval(secs => GREATEST(COALESCE(p_after_seconds, 900), 1)))
        ORDER BY since, p.payment_id
        LIMIT LEAST(GREATEST(COALESCE(p_limit, 200), 1), 200)
    ) r;
$$;
