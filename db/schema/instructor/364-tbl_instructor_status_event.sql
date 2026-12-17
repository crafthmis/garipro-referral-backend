-- Every suspension and reinstatement of an instructor: what, why (reason), where the decision came
-- from (source, free text such as "complaint from a driving school"), who acted and when
-- (date_created). Rows are kept forever.
CREATE TABLE IF NOT EXISTS public.tbl_instructor_status_event (
    ise_id        SERIAL PRIMARY KEY,
    usr_id        INTEGER NOT NULL,
    action        VARCHAR(20) NOT NULL,
    reason        VARCHAR(500) NOT NULL,
    source        VARCHAR(300) NOT NULL,
    acted_by      INTEGER NOT NULL,
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_instructor_status_event_user ON public.tbl_instructor_status_event (usr_id, date_created);
