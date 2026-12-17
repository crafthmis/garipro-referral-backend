-- Which roles a user holds (the primary role is also in tbl_user.role).
CREATE TABLE IF NOT EXISTS public.tbl_user_role (
    ur_id        SERIAL PRIMARY KEY,
    usr_id       INTEGER NOT NULL,
    role_id      INTEGER NOT NULL,
    date_created TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
