-- Every change of an instructor's school or branch (by the instructor, by staff, or by a school
-- merge). reason is NULL when the instructor changed it themselves.
CREATE TABLE IF NOT EXISTS public.tbl_instructor_placement_change (
    ipc_id           SERIAL PRIMARY KEY,
    usr_id           INTEGER NOT NULL,
    old_school_id    INTEGER NOT NULL,
    new_school_id    INTEGER NOT NULL,
    old_branch_text  VARCHAR(150) NULL,
    new_branch_text  VARCHAR(150) NULL,
    changed_by       INTEGER NOT NULL,
    reason           VARCHAR(500) NULL,
    date_created     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_instructor_placement_change_user ON public.tbl_instructor_placement_change (usr_id, date_created);
