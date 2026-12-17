-- A referral: one person (an instructor or staff) invites one future instructor by ID number and
-- contact. The one-time link carries a random token; ONLY its SHA-256 hash (token_hash) is stored, the
-- token itself never is. national_id_number, email and phone are deterministic ciphertext (the Go db
-- layer encrypts them by name); the number is the normalised number alone, id_type_id is stored
-- additionally. status: open | used | revoked | locked (an open referral past expires_at counts as
-- expired; it is not rewritten). attempts counts the wrong verifications (five lock the link).
CREATE TABLE IF NOT EXISTS public.tbl_instructor_referral (
    referral_id         SERIAL PRIMARY KEY,
    token_hash          VARCHAR(64) NOT NULL,
    referrer_usr_id     INTEGER NOT NULL,
    id_type_id          INTEGER NOT NULL,
    national_id_number  VARCHAR(500) NOT NULL,
    email               VARCHAR(500) NULL,
    phone               VARCHAR(500) NULL,
    first_name          VARCHAR(100) NULL,
    status              VARCHAR(20) NOT NULL DEFAULT 'open',
    attempts            INTEGER NOT NULL DEFAULT 0,
    expires_at          TIMESTAMP WITHOUT TIME ZONE NOT NULL,
    used_at             TIMESTAMP WITHOUT TIME ZONE NULL,
    application_id      INTEGER NULL,
    revoked_by          INTEGER NULL,
    revoked_at          TIMESTAMP WITHOUT TIME ZONE NULL,
    date_created        TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated        TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_instructor_referral_referrer ON public.tbl_instructor_referral (referrer_usr_id, date_created);
CREATE INDEX IF NOT EXISTS ix_instructor_referral_national_id ON public.tbl_instructor_referral (national_id_number);
CREATE INDEX IF NOT EXISTS ix_instructor_referral_status ON public.tbl_instructor_referral (status, date_created);
