-- Procedure: public.spo_record_stuck_alert
-- Records that a stuck payment is being alerted. out_is_new is TRUE the first time a (kind, payment) is recorded and
-- FALSE on every repeat, so the watcher alerts once.

CREATE OR REPLACE PROCEDURE public.spo_record_stuck_alert(
    p_kind         VARCHAR(30),
    p_ref_id       BIGINT,
    OUT out_is_new BOOLEAN
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_id BIGINT;
BEGIN
    INSERT INTO public.tbl_mpesa_stuck_alert (kind, ref_id)
    VALUES (p_kind, p_ref_id)
    ON CONFLICT (kind, ref_id) DO NOTHING
    RETURNING alert_id INTO v_id;
    out_is_new := v_id IS NOT NULL;
END;
$$;
