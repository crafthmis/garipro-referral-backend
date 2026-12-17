-- Foreign keys of tbl_purchase and the link back from tbl_mpesa_payment. Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_purchase_user') THEN
        ALTER TABLE public.tbl_purchase ADD CONSTRAINT fk_purchase_user
            FOREIGN KEY (user_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_purchase_mpesa_payment') THEN
        ALTER TABLE public.tbl_purchase ADD CONSTRAINT fk_purchase_mpesa_payment
            FOREIGN KEY (mpesa_payment_id) REFERENCES public.tbl_mpesa_payment (payment_id);
    END IF;
    -- NOT VALID: checks new and changed rows only; rows written before the purchase table existed are not scanned.
    -- Only course_category payments carry a purchase id here, so payments of other purposes are not constrained.
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_mpesa_payment_purchase') THEN
        ALTER TABLE public.tbl_mpesa_payment ADD CONSTRAINT fk_mpesa_payment_purchase
            FOREIGN KEY (purchase_id) REFERENCES public.tbl_purchase (purchase_id) NOT VALID;
    END IF;
END $$;
