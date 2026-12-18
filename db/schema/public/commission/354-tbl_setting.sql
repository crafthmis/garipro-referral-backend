-- Plain key/value settings changed at run time (R4). Key in use: payouts_paused ('true' or 'false').
CREATE TABLE IF NOT EXISTS public.tbl_setting (
    setting_key    VARCHAR(50)  PRIMARY KEY,
    setting_value  VARCHAR(200) NOT NULL,
    date_created   TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated   TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
