-- Function: public.fnc_get_active_pending_payment_for_user
-- The user's most recent still-pending payment inside the window (duplicate-window protection), or NULL.
-- Stops a second STK prompt being opened while an earlier one is unresolved.

CREATE OR REPLACE FUNCTION public.fnc_get_active_pending_payment_for_user(
    p_user_id        BIGINT,
    p_window_seconds INTEGER
)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    RETURN (
        SELECT jsonb_build_object(
            'payment_id',           p.payment_id,
            'checkout_request_id',  p.checkout_request_id,
            'user_id',              p.user_id,
            'phone_number',         p.phone_number,
            'purchase_id',          p.purchase_id,
            'purpose',              p.purpose,
            'amount_kes',           p.amount_kes,
            'status',               p.status,
            'mpesa_receipt_number', p.mpesa_receipt_number,
            'fulfilled',            (p.fulfilled_at IS NOT NULL),
            'initiated_at',         to_char(p.initiated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'completed_at',         to_char(p.completed_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'date_created',         to_char(p.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'last_updated',         to_char(p.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
        )
        FROM public.tbl_mpesa_payment p
        WHERE p.user_id = p_user_id
          AND p.status  = 'pending'
          AND p.initiated_at > CURRENT_TIMESTAMP - make_interval(secs => p_window_seconds)
        ORDER BY p.initiated_at DESC
        LIMIT 1
    );
END;
$$;
