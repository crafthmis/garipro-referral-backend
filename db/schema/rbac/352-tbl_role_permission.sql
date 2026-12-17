-- Which permissions a role holds.
CREATE TABLE IF NOT EXISTS public.tbl_role_permission (
    rp_id        SERIAL PRIMARY KEY,
    role_id      INTEGER NOT NULL,
    prm_id       INTEGER NOT NULL,
    date_created TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
