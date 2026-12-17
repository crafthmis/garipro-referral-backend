-- Permissions, named resource.action (for example schools.create).
CREATE TABLE IF NOT EXISTS public.tbl_permission (
    prm_id       SERIAL PRIMARY KEY,
    name         VARCHAR(80)  NOT NULL,
    resource     VARCHAR(40)  NOT NULL,
    action       VARCHAR(40)  NOT NULL,
    description  VARCHAR(200) NULL,
    date_created TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_permission_name UNIQUE (name)
);
