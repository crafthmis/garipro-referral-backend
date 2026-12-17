-- Writes one audit row. details must carry ids and counts only.
CREATE OR REPLACE PROCEDURE public.spo_audit_log_write(
    IN p_action TEXT,
    IN p_actor_id INTEGER,
    IN p_resource TEXT,
    IN p_resource_id INTEGER,
    IN p_details JSONB
)
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO public.tbl_audit_log(action, actor_id, resource, resource_id, details, date_created, last_updated)
    VALUES (p_action, p_actor_id, p_resource, p_resource_id, COALESCE(p_details, '{}'::jsonb), LOCALTIMESTAMP, LOCALTIMESTAMP);
END;
$$;
