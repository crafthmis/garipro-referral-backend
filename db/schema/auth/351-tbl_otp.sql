-- One row per code sent. Only the HMAC hash of the code is stored, never the code.
-- Rows are kept (not deleted) so the per-hour send count can be taken from date_created.
CREATE TABLE IF NOT EXISTS public.tbl_otp (
    otp_id         SERIAL PRIMARY KEY,
    usr_id         INTEGER      NOT NULL,
    code_hash      VARCHAR(128) NOT NULL,
    expires_at     TIMESTAMP WITHOUT TIME ZONE NOT NULL,
    attempts       INTEGER      NOT NULL DEFAULT 0,
    used_at        TIMESTAMP WITHOUT TIME ZONE NULL,
    invalidated_at TIMESTAMP WITHOUT TIME ZONE NULL,
    date_created   TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated   TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_otp_user_created ON public.tbl_otp (usr_id, date_created);
