-- Every purchase for staff, newest first, same keys as fnc_get_my_purchases. NULL or empty p_status and
-- p_category_code mean no filter; p_limit NULL or 0 means no limit; p_offset NULL means 0.
CREATE OR REPLACE FUNCTION public.fnc_get_purchases(
    p_status VARCHAR, p_category_code VARCHAR, p_limit INTEGER, p_offset INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT COALESCE(jsonb_agg(x.j ORDER BY x.date_created DESC, x.purchase_id DESC), '[]'::jsonb)
    FROM (
        SELECT p.purchase_id, p.date_created, jsonb_build_object(
            'purchase_id', p.purchase_id,
            'user_id', p.user_id,
            'student_name', btrim(u.first_name || ' ' || u.last_name),
            'category_code', p.category_code,
            'category_label', COALESCE(l.name, p.category_code),
            'amount', p.amount,
            'net_amount', p.net_amount,
            'vat_amount', p.vat_amount,
            'status', p.status,
            'mpesa_payment_id', p.mpesa_payment_id,
            'mpesa_receipt_number', m.mpesa_receipt_number,
            'paid_at', to_char(p.paid_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'date_created', to_char(p.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) AS j
        FROM public.tbl_purchase p
        JOIN public.tbl_user u ON u.usr_id = p.user_id
        LEFT JOIN public.tbl_core_lov_type t ON t.name = 'licence_categories'
        LEFT JOIN public.tbl_core_lov l ON l.lov_type_id = t.lov_type_id AND l.code = p.category_code
        LEFT JOIN public.tbl_mpesa_payment m ON m.payment_id = p.mpesa_payment_id
        WHERE (COALESCE(p_status, '') = '' OR p.status = p_status)
          AND (COALESCE(p_category_code, '') = '' OR p.category_code = p_category_code)
        ORDER BY p.date_created DESC, p.purchase_id DESC
        LIMIT NULLIF(COALESCE(p_limit, 0), 0) OFFSET GREATEST(COALESCE(p_offset, 0), 0)
    ) x;
$$;
