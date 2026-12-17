-- Minimal generic audit log. details holds ids and counts only, never names, phones or codes.
CREATE TABLE IF NOT EXISTS public.tbl_audit_log (
    audit_id      BIGSERIAL PRIMARY KEY,
    action        VARCHAR(50) NOT NULL,
    actor_id      INTEGER NULL,
    resource      VARCHAR(50) NOT NULL,
    resource_id   INTEGER NULL,
    details       JSONB NOT NULL DEFAULT '{}',
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_audit_log_resource ON public.tbl_audit_log (resource, resource_id);
