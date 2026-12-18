-- Builds the Friday payout batch. Once per friday_date: a second call returns status exists and changes nothing.
-- Stops with paused_switch while the setting payouts_paused is 'true'. Earner rule: all payable rows (clawbacks
-- included) are summed; the earner is paid only with a verified detail row that has a phone and a PIN,
-- payout_hold_until empty or passed, no calendar day with more than p_spike_sales referral rows among the payable
-- rows, and a total >= p_min_amount (and > 0). Others stay payable and count in held_back_count.
-- If p_cap_amount > 0 and the payouts would total more, nothing is batched and the batch is saved as paused
-- (note 'paused_cap'). wht_due_date = five working days (Mon-Fri) after the Friday date.
-- p_result = {status: created|exists|paused_switch|paused_cap|nothing, batch_id, payout_count, held_back_count,
--             total_net, total_gross, total_wht}. A batch row is saved only for created and paused_cap.
CREATE OR REPLACE PROCEDURE public.spo_payout_batch_build(
    IN p_friday_date DATE,
    IN p_min_amount NUMERIC,
    IN p_cap_amount NUMERIC,
    IN p_spike_sales INTEGER,
    OUT p_result jsonb
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_b public.tbl_payout_batch%ROWTYPE;
    v_id BIGINT;
    v_earners INTEGER;
    v_users INTEGER[];
    v_count INTEGER;
    v_held INTEGER;
    v_net NUMERIC;
    v_gross NUMERIC;
    v_wht NUMERIC;
    v_due DATE;
    v_added INTEGER := 0;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('payout_batch:' || p_friday_date::text));

    SELECT * INTO v_b FROM public.tbl_payout_batch WHERE friday_date = p_friday_date;
    IF FOUND THEN
        p_result := jsonb_build_object('status', 'exists', 'batch_id', v_b.batch_id, 'payout_count', v_b.payout_count,
            'held_back_count', v_b.held_back_count, 'total_net', v_b.total_net, 'total_gross', v_b.total_gross,
            'total_wht', v_b.total_wht);
        RETURN;
    END IF;

    IF COALESCE(public.fnc_get_setting('payouts_paused'), 'false') = 'true' THEN
        p_result := jsonb_build_object('status', 'paused_switch', 'batch_id', NULL, 'payout_count', 0,
            'held_back_count', 0, 'total_net', 0, 'total_gross', 0, 'total_wht', 0);
        RETURN;
    END IF;

    SELECT count(DISTINCT usr_id) INTO v_earners FROM public.tbl_commission WHERE status = 'payable';

    SELECT COALESCE(array_agg(e.usr_id), '{}'::INTEGER[]) INTO v_users
      FROM (SELECT c.usr_id, sum(c.net_amount) AS total
              FROM public.tbl_commission c WHERE c.status = 'payable' GROUP BY c.usr_id) e
      JOIN public.tbl_payout_detail d ON d.usr_id = e.usr_id
     WHERE d.verified
       AND COALESCE(d.mpesa_phone, '') <> ''
       AND COALESCE(d.kra_pin, '') <> ''
       AND (d.payout_hold_until IS NULL OR d.payout_hold_until <= LOCALTIMESTAMP)
       AND e.total > 0
       AND e.total >= COALESCE(p_min_amount, 0)
       AND NOT EXISTS (
            SELECT 1 FROM public.tbl_commission s
             WHERE s.usr_id = e.usr_id AND s.status = 'payable' AND s.kind = 'referral'
             GROUP BY s.date_created::date
            HAVING count(*) > COALESCE(p_spike_sales, 2147483647));

    v_count := COALESCE(array_length(v_users, 1), 0);
    v_held := v_earners - v_count;

    IF v_count = 0 THEN
        p_result := jsonb_build_object('status', 'nothing', 'batch_id', NULL, 'payout_count', 0,
            'held_back_count', v_held, 'total_net', 0, 'total_gross', 0, 'total_wht', 0);
        RETURN;
    END IF;

    SELECT sum(net_amount), sum(gross_amount), sum(wht_amount) INTO v_net, v_gross, v_wht
      FROM public.tbl_commission WHERE status = 'payable' AND usr_id = ANY (v_users);

    v_due := p_friday_date;
    WHILE v_added < 5 LOOP
        v_due := v_due + 1;
        IF EXTRACT(ISODOW FROM v_due) < 6 THEN v_added := v_added + 1; END IF;
    END LOOP;

    IF COALESCE(p_cap_amount, 0) > 0 AND v_net > p_cap_amount THEN
        INSERT INTO public.tbl_payout_batch (friday_date, status, payout_count, held_back_count, total_net,
            total_gross, total_wht, wht_due_date, note, date_created, last_updated)
        VALUES (p_friday_date, 'paused', 0, v_earners, 0, 0, 0, v_due,
            'paused_cap: payouts of ' || v_net::text || ' exceed the cap ' || p_cap_amount::text,
            CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
        RETURNING batch_id INTO v_id;
        CALL public.spo_audit_log_write('payout_batch_build', NULL, 'payout_batch', v_id::INTEGER,
            jsonb_build_object('status', 'paused_cap', 'earners', v_count));
        p_result := jsonb_build_object('status', 'paused_cap', 'batch_id', v_id, 'payout_count', 0,
            'held_back_count', v_earners, 'total_net', v_net, 'total_gross', v_gross, 'total_wht', v_wht);
        RETURN;
    END IF;

    INSERT INTO public.tbl_payout_batch (friday_date, status, payout_count, held_back_count, total_net,
        total_gross, total_wht, wht_due_date, date_created, last_updated)
    VALUES (p_friday_date, 'open', v_count, v_held, v_net, v_gross, v_wht, v_due, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
    RETURNING batch_id INTO v_id;

    INSERT INTO public.tbl_payout (batch_id, usr_id, mpesa_phone, amount, gross_amount, wht_amount, status,
        date_created, last_updated)
    SELECT v_id, c.usr_id, d.mpesa_phone, sum(c.net_amount), sum(c.gross_amount), sum(c.wht_amount), 'pending',
           CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
      FROM public.tbl_commission c
      JOIN public.tbl_payout_detail d ON d.usr_id = c.usr_id
     WHERE c.status = 'payable' AND c.usr_id = ANY (v_users)
     GROUP BY c.usr_id, d.mpesa_phone;

    UPDATE public.tbl_commission c
       SET status = 'batched', payout_id = po.payout_id, last_updated = CURRENT_TIMESTAMP
      FROM public.tbl_payout po
     WHERE po.batch_id = v_id AND po.usr_id = c.usr_id
       AND c.status = 'payable' AND c.usr_id = ANY (v_users);

    CALL public.spo_audit_log_write('payout_batch_build', NULL, 'payout_batch', v_id::INTEGER,
        jsonb_build_object('status', 'created', 'payouts', v_count, 'held_back', v_held));
    p_result := jsonb_build_object('status', 'created', 'batch_id', v_id, 'payout_count', v_count,
        'held_back_count', v_held, 'total_net', v_net, 'total_gross', v_gross, 'total_wht', v_wht);
END;
$$;
