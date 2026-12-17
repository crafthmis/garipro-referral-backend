-- Users of the referral system (R0). email and phone are stored as deterministic ciphertext
-- (db.InitializeEncryption), so the unique constraints compare ciphertext.
CREATE TABLE IF NOT EXISTS public.tbl_user (
    usr_id           SERIAL PRIMARY KEY,
    first_name       VARCHAR(100) NOT NULL,
    last_name        VARCHAR(100) NOT NULL,
    email            VARCHAR(500) NOT NULL,
    phone            VARCHAR(500) NOT NULL,
    role             VARCHAR(30)  NOT NULL DEFAULT 'student',
    enabled          BOOLEAN      NOT NULL DEFAULT TRUE,
    otp_locked_until TIMESTAMP WITHOUT TIME ZONE NULL,
    date_created     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_user_email UNIQUE (email),
    CONSTRAINT uq_user_phone UNIQUE (phone),
    CONSTRAINT chk_user_role CHECK (role IN ('student', 'instructor', 'content_creator', 'admin'))
);
