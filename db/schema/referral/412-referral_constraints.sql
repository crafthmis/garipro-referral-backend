-- Keys, checks and unique indexes of the referrals. Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_referral_referrer') THEN
        ALTER TABLE public.tbl_instructor_referral ADD CONSTRAINT fk_instructor_referral_referrer
            FOREIGN KEY (referrer_usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_referral_id_type') THEN
        ALTER TABLE public.tbl_instructor_referral ADD CONSTRAINT fk_instructor_referral_id_type
            FOREIGN KEY (id_type_id) REFERENCES public.tbl_core_lov (lov_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_referral_application') THEN
        ALTER TABLE public.tbl_instructor_referral ADD CONSTRAINT fk_instructor_referral_application
            FOREIGN KEY (application_id) REFERENCES public.tbl_instructor_application (app_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_referral_revoked_by') THEN
        ALTER TABLE public.tbl_instructor_referral ADD CONSTRAINT fk_instructor_referral_revoked_by
            FOREIGN KEY (revoked_by) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_instructor_referral_status') THEN
        ALTER TABLE public.tbl_instructor_referral ADD CONSTRAINT chk_instructor_referral_status
            CHECK (status IN ('open', 'used', 'revoked', 'locked'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_instructor_referral_contact') THEN
        ALTER TABLE public.tbl_instructor_referral ADD CONSTRAINT chk_instructor_referral_contact
            CHECK (email IS NOT NULL OR phone IS NOT NULL);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uq_instructor_referral_token ON public.tbl_instructor_referral (token_hash);
-- One open referral per ID number: a new referral revokes the earlier open one first.
CREATE UNIQUE INDEX IF NOT EXISTS uq_instructor_referral_open_id ON public.tbl_instructor_referral (national_id_number) WHERE status = 'open';
