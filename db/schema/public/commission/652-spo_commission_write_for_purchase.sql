-- Writes the commission rows of a paid purchase: a referral row (instructor, net commission_instructor) when
-- referrer_usr_id is set and a revenue_share row (content creator, net commission_creator) when creator_usr_id is set.
-- No-op unless the purchase is paid. Idempotent (ON CONFLICT DO NOTHING). Rates are those in force today:
-- gross = round(net / (1 - wht_rate / 100), 2), wht_amount = gross - net; hold_until = paid_at + commission_hold_days.
CREATE OR REPLACE PROCEDURE public.spo_commission_write_for_purchase(IN p_purchase_id BIGINT)
LANGUAGE plpgsql
AS $$
DECLARE
    v_p public.tbl_purchase%ROWTYPE;
    v_wht NUMERIC := COALESCE(public.fnc_get_rate('wht_rate', CURRENT_DATE), 0);
    v_days INTEGER := COALESCE(public.fnc_get_rate('commission_hold_days', CURRENT_DATE), 7)::INTEGER;
    v_net NUMERIC;
    v_gross NUMERIC;
    v_hold TIMESTAMP;
    v_written INTEGER := 0;
    v_rows INTEGER;
BEGIN
    SELECT * INTO v_p FROM public.tbl_purchase WHERE purchase_id = p_purchase_id;
    IF NOT FOUND OR v_p.status <> 'paid' OR v_wht >= 100 THEN
        RETURN;
    END IF;
    v_hold := COALESCE(v_p.paid_at, LOCALTIMESTAMP) + make_interval(days => v_days);

    IF v_p.referrer_usr_id IS NOT NULL THEN
        v_net := public.fnc_get_rate('commission_instructor', CURRENT_DATE);
        IF v_net IS NOT NULL AND v_net > 0 THEN
            v_gross := round(v_net / (1 - v_wht / 100), 2);
            INSERT INTO public.tbl_commission (purchase_id, usr_id, earner_role, kind, net_amount, gross_amount,
                wht_amount, wht_rate, status, hold_until, date_created, last_updated)
            VALUES (p_purchase_id, v_p.referrer_usr_id, 'instructor', 'referral', v_net, v_gross,
                v_gross - v_net, v_wht, 'held', v_hold, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
            ON CONFLICT DO NOTHING;
            GET DIAGNOSTICS v_rows = ROW_COUNT;
            v_written := v_written + v_rows;
        END IF;
    END IF;

    IF v_p.creator_usr_id IS NOT NULL THEN
        v_net := public.fnc_get_rate('commission_creator', CURRENT_DATE);
        IF v_net IS NOT NULL AND v_net > 0 THEN
            v_gross := round(v_net / (1 - v_wht / 100), 2);
            INSERT INTO public.tbl_commission (purchase_id, usr_id, earner_role, kind, net_amount, gross_amount,
                wht_amount, wht_rate, status, hold_until, date_created, last_updated)
            VALUES (p_purchase_id, v_p.creator_usr_id, 'content_creator', 'revenue_share', v_net, v_gross,
                v_gross - v_net, v_wht, 'held', v_hold, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
            ON CONFLICT DO NOTHING;
            GET DIAGNOSTICS v_rows = ROW_COUNT;
            v_written := v_written + v_rows;
        END IF;
    END IF;

    IF v_written > 0 THEN
        CALL public.spo_audit_log_write('commission_write', NULL, 'purchase', p_purchase_id::INTEGER,
            jsonb_build_object('rows', v_written));
    END IF;
END;
$$;
