-- A branch of a registered school. status: unverified | verified | merged. A branch is 'merged' only
-- when its school was merged into another and the target already had a branch of the same normalised
-- name; it then stays under the old (merged) school and merged_into names the surviving branch.
CREATE TABLE IF NOT EXISTS public.tbl_school_branch (
    branch_id        SERIAL PRIMARY KEY,
    school_id        INTEGER NOT NULL,
    name             VARCHAR(150) NOT NULL,
    normalised_name  VARCHAR(150) NOT NULL,
    town             VARCHAR(100) NOT NULL DEFAULT '',
    county           VARCHAR(100) NOT NULL,
    status           VARCHAR(20) NOT NULL DEFAULT 'unverified',
    merged_into      INTEGER NULL,
    created_by       INTEGER NOT NULL,
    date_created     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_school_branch_name_trgm
    ON public.tbl_school_branch USING gin (normalised_name gin_trgm_ops);
