-- Procedure: public.spo_unrecord_stuck_alert
-- Takes back spo_record_stuck_alert when the alert could not be sent, so the next pass retries.

CREATE OR REPLACE PROCEDURE public.spo_unrecord_stuck_alert(
    p_kind   VARCHAR(30),
    p_ref_id BIGINT
)
LANGUAGE plpgsql
AS $$
BEGIN
    DELETE FROM public.tbl_mpesa_stuck_alert WHERE kind = p_kind AND ref_id = p_ref_id;
END;
$$;
