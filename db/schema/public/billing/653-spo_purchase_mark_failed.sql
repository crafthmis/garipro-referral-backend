-- Marks a pending purchase failed (payment declined, cancelled or timed out). Idempotent: only pending changes;
-- anything else, or an unknown id, is left alone without an error. A failed purchase can be started again.
CREATE OR REPLACE PROCEDURE public.spo_purchase_mark_failed(IN p_purchase_id BIGINT)
LANGUAGE plpgsql
AS $$
BEGIN
    UPDATE public.tbl_purchase
       SET status = 'failed', last_updated = CURRENT_TIMESTAMP
     WHERE purchase_id = p_purchase_id AND status = 'pending';
END;
$$;
