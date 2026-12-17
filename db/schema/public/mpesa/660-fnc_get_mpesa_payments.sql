-- Function: public.fnc_get_mpesa_payments
-- Paged payment list as JSONB {payments, total_count, limit, offset}, newest first. Filters are optional (NULL = all):
-- user, status, purpose, date range. phone_number is returned as stored (encrypted); Go decrypts and masks it.

CREATE OR REPLACE FUNCTION public.fnc_get_mpesa_payments(
    p_user_id   BIGINT       DEFAULT NULL,
    p_status    VARCHAR(20)  DEFAULT NULL,
    p_purpose   VARCHAR(50)  DEFAULT NULL,
    p_date_from TIMESTAMP    DEFAULT NULL,
    p_date_to   TIMESTAMP    DEFAULT NULL,
    p_limit     INTEGER      DEFAULT 50,
    p_offset    INTEGER      DEFAULT 0
)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
AS $$
DECLARE
    v_limit  INTEGER := LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200);
    v_offset INTEGER := GREATEST(COALESCE(p_offset, 0), 0);
    v_total  INTEGER;
BEGIN
    SELECT COUNT(*) INTO v_total
    FROM public.tbl_mpesa_payment p
    WHERE (p_user_id IS NULL OR p.user_id = p_user_id)
      AND (p_status IS NULL OR p.status = p_status)
      AND (p_purpose IS NULL OR p.purpose = p_purpose)
      AND (p_date_from IS NULL OR p.initiated_at >= p_date_from)
      AND (p_date_to IS NULL OR p.initiated_at < p_date_to);

    RETURN jsonb_build_object(
        'payments', COALESCE((
            SELECT jsonb_agg(row ORDER BY ord DESC, pid DESC) FROM (
                SELECT p.initiated_at AS ord, p.payment_id AS pid,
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
                        'gateway_message',      p.gateway_message,
                        'fulfilled',            (p.fulfilled_at IS NOT NULL),
                        'initiated_at',         to_char(p.initiated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                        'completed_at',         to_char(p.completed_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                        'date_created',         to_char(p.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                        'last_updated',         to_char(p.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
                    ) AS row
                FROM public.tbl_mpesa_payment p
                WHERE (p_user_id IS NULL OR p.user_id = p_user_id)
                  AND (p_status IS NULL OR p.status = p_status)
                  AND (p_purpose IS NULL OR p.purpose = p_purpose)
                  AND (p_date_from IS NULL OR p.initiated_at >= p_date_from)
                  AND (p_date_to IS NULL OR p.initiated_at < p_date_to)
                ORDER BY p.initiated_at DESC, p.payment_id DESC
                LIMIT v_limit OFFSET v_offset
            ) s
        ), '[]'::jsonb),
        'total_count', v_total,
        'limit', v_limit,
        'offset', v_offset
    );
END;
$$;
