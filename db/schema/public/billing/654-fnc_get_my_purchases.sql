-- A student's own purchases, newest first. Keys: purchase_id, user_id, student_name, category_code,
-- category_label, amount, net_amount, vat_amount, status, mpesa_payment_id, mpesa_receipt_number, paid_at,
-- date_created (timestamps 'YYYY-MM-DD"T"HH24:MI:SS"Z"' or null).
CREATE OR REPLACE FUNCTION public.fnc_get_my_purchases(p_user_id INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT COALESCE(jsonb_agg(jsonb_build_object(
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
        'date_created', to_char(p.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
    ) ORDER BY p.date_created DESC, p.purchase_id DESC), '[]'::jsonb)
    FROM public.tbl_purchase p
    JOIN public.tbl_user u ON u.usr_id = p.user_id
    LEFT JOIN public.tbl_core_lov_type t ON t.name = 'licence_categories'
    LEFT JOIN public.tbl_core_lov l ON l.lov_type_id = t.lov_type_id AND l.code = p.category_code
    LEFT JOIN public.tbl_mpesa_payment m ON m.payment_id = p.mpesa_payment_id
    WHERE p.user_id = p_user_id;
$$;
