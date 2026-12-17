-- One row per staff edit of a registry school (spo_school_edit, 663): who, why and what changed.
-- changes holds {field: {old, new}} for the fields that really changed (name, town, county,
-- licence_number); edited_by is a user id (users live in the auth domain, so no foreign key).
CREATE TABLE IF NOT EXISTS public.tbl_school_edit (
    se_id         SERIAL PRIMARY KEY,
    school_id     INTEGER NOT NULL REFERENCES public.tbl_school_registry (school_id),
    edited_by     INTEGER NOT NULL,
    reason        VARCHAR(500) NOT NULL,
    changes       JSONB NOT NULL DEFAULT '{}',
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_school_edit_school ON public.tbl_school_edit (school_id, date_created);
