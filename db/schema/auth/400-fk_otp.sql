DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_otp_user') THEN
        ALTER TABLE public.tbl_otp
            ADD CONSTRAINT fk_otp_user FOREIGN KEY (usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
END $$;
