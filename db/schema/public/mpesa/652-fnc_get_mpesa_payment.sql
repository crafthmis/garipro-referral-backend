-- Function: public.fnc_get_mpesa_payment
-- One payment by checkout_request_id or by the temporary reference it was created with, as JSONB (NULL when none).
-- phone_number is returned as stored (encrypted); Go decrypts and masks it.

CREATE OR REPLACE FUNCTION public.fnc_get_mpesa_payment(
    p_checkout_request_id VARCHAR(100)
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
            'merchant_request_id',  p.merchant_request_id,
            'user_id',              p.user_id,
            'phone_number',         p.phone_number,
            'purchase_id',          p.purchase_id,
            'purpose',              p.purpose,
            'amount_kes',           p.amount_kes,
            'status',               p.status,
            'mpesa_receipt_number', p.mpesa_receipt_number,
            'gateway_message',      p.gateway_message,
            'fulfilled',            (p.fulfilled_at IS NOT NULL),
            'initiated_at',         to_char(p.initiated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'completed_at',         to_char(p.completed_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'date_created',         to_char(p.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'last_updated',         to_char(p.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
        )
        FROM public.tbl_mpesa_payment p
        WHERE p.checkout_request_id = p_checkout_request_id
           OR p.initial_reference   = p_checkout_request_id
        ORDER BY p.payment_id DESC
        LIMIT 1
    );
END;
$$;
