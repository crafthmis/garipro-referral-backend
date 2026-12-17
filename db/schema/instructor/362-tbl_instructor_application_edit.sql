-- One row per staff edit of a pending application: who, why and WHICH fields changed (names only,
-- never the values, which are personal data).
CREATE TABLE IF NOT EXISTS public.tbl_instructor_application_edit (
    edit_id       SERIAL PRIMARY KEY,
    app_id        INTEGER NOT NULL,
    edited_by     INTEGER NOT NULL,
    reason        VARCHAR(500) NOT NULL,
    fields        JSONB NOT NULL DEFAULT '[]',
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_instructor_application_edit_app ON public.tbl_instructor_application_edit (app_id);
