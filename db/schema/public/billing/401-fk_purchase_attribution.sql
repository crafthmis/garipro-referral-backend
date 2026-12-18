-- Foreign keys of the purchase attribution columns to tbl_user. Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_purchase_referrer') THEN
        ALTER TABLE public.tbl_purchase ADD CONSTRAINT fk_purchase_referrer
            FOREIGN KEY (referrer_usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_purchase_creator') THEN
        ALTER TABLE public.tbl_purchase ADD CONSTRAINT fk_purchase_creator
            FOREIGN KEY (creator_usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
END $$;
