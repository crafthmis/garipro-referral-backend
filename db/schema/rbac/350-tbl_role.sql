-- Roles of the referral system (single tenant, public schema). Seeded by 850-seed_rbac.sql.
CREATE TABLE IF NOT EXISTS public.tbl_role (
    role_id      SERIAL PRIMARY KEY,
    name         VARCHAR(30)  NOT NULL,
    description  VARCHAR(200) NULL,
    date_created TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_role_name UNIQUE (name)
);
