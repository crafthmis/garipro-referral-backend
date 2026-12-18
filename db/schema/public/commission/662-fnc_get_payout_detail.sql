-- An earner's payout details {mpesa_phone, kra_pin, verified, payout_hold_until}, or SQL NULL when none was saved.
CREATE OR REPLACE FUNCTION public.fnc_get_payout_detail(p_usr_id INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'mpesa_phone', d.mpesa_phone,
        'kra_pin', d.kra_pin,
        'verified', d.verified,
        'payout_hold_until', to_char(d.payout_hold_until, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
    FROM public.tbl_payout_detail d
    WHERE d.usr_id = p_usr_id;
$$;
