-- An earner's commissions, newest first, with totals of net_amount per status. balance = held + payable + batched.
-- Returns {"totals": {held, payable, batched, paid, balance}, "commissions": [...]}.
CREATE OR REPLACE FUNCTION public.fnc_get_my_commissions(p_usr_id INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'totals', jsonb_build_object(
            'held',     COALESCE(sum(c.net_amount) FILTER (WHERE c.status = 'held'), 0),
            'payable',  COALESCE(sum(c.net_amount) FILTER (WHERE c.status = 'payable'), 0),
            'batched',  COALESCE(sum(c.net_amount) FILTER (WHERE c.status = 'batched'), 0),
            'paid',     COALESCE(sum(c.net_amount) FILTER (WHERE c.status = 'paid'), 0),
            'balance',  COALESCE(sum(c.net_amount) FILTER (WHERE c.status IN ('held', 'payable', 'batched')), 0)),
        'commissions', COALESCE(jsonb_agg(jsonb_build_object(
            'commission_id', c.commission_id,
            'purchase_id', c.purchase_id,
            'kind', c.kind,
            'earner_role', c.earner_role,
            'gross_amount', c.gross_amount,
            'wht_amount', c.wht_amount,
            'net_amount', c.net_amount,
            'wht_rate', c.wht_rate,
            'status', c.status,
            'hold_until', to_char(c.hold_until, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'payout_id', c.payout_id,
            'paid_at', to_char(c.paid_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'date_created', to_char(c.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
            ORDER BY c.date_created DESC, c.commission_id DESC), '[]'::jsonb))
    FROM public.tbl_commission c
    WHERE c.usr_id = p_usr_id;
$$;
