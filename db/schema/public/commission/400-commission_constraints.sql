-- Foreign keys, checks and indexes of the commission tables (R4). Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_commission_purchase') THEN
        ALTER TABLE public.tbl_commission ADD CONSTRAINT fk_commission_purchase
            FOREIGN KEY (purchase_id) REFERENCES public.tbl_purchase (purchase_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_commission_user') THEN
        ALTER TABLE public.tbl_commission ADD CONSTRAINT fk_commission_user
            FOREIGN KEY (usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_commission_payout') THEN
        ALTER TABLE public.tbl_commission ADD CONSTRAINT fk_commission_payout
            FOREIGN KEY (payout_id) REFERENCES public.tbl_payout (payout_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_commission_reverses') THEN
        ALTER TABLE public.tbl_commission ADD CONSTRAINT fk_commission_reverses
            FOREIGN KEY (reverses_commission_id) REFERENCES public.tbl_commission (commission_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_commission_role') THEN
        ALTER TABLE public.tbl_commission ADD CONSTRAINT chk_commission_role
            CHECK (earner_role IN ('instructor', 'content_creator'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_commission_kind') THEN
        ALTER TABLE public.tbl_commission ADD CONSTRAINT chk_commission_kind
            CHECK (kind IN ('referral', 'revenue_share', 'clawback'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_commission_status') THEN
        ALTER TABLE public.tbl_commission ADD CONSTRAINT chk_commission_status
            CHECK (status IN ('held', 'payable', 'batched', 'paid', 'reversed'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_commission_sign') THEN
        ALTER TABLE public.tbl_commission ADD CONSTRAINT chk_commission_sign
            CHECK ((kind = 'clawback' AND net_amount < 0) OR (kind <> 'clawback' AND net_amount > 0));
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_payout_batch') THEN
        ALTER TABLE public.tbl_payout ADD CONSTRAINT fk_payout_batch
            FOREIGN KEY (batch_id) REFERENCES public.tbl_payout_batch (batch_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_payout_user') THEN
        ALTER TABLE public.tbl_payout ADD CONSTRAINT fk_payout_user
            FOREIGN KEY (usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_payout_status') THEN
        ALTER TABLE public.tbl_payout ADD CONSTRAINT chk_payout_status
            CHECK (status IN ('pending', 'sending', 'paid', 'failed'));
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uq_payout_batch_friday') THEN
        ALTER TABLE public.tbl_payout_batch ADD CONSTRAINT uq_payout_batch_friday UNIQUE (friday_date);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_payout_batch_status') THEN
        ALTER TABLE public.tbl_payout_batch ADD CONSTRAINT chk_payout_batch_status
            CHECK (status IN ('open', 'paused', 'closed'));
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uq_payout_detail_user') THEN
        ALTER TABLE public.tbl_payout_detail ADD CONSTRAINT uq_payout_detail_user UNIQUE (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_payout_detail_user') THEN
        ALTER TABLE public.tbl_payout_detail ADD CONSTRAINT fk_payout_detail_user
            FOREIGN KEY (usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_payout_detail_verified_by') THEN
        ALTER TABLE public.tbl_payout_detail ADD CONSTRAINT fk_payout_detail_verified_by
            FOREIGN KEY (verified_by) REFERENCES public.tbl_user (usr_id);
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uq_commission_purchase_kind
    ON public.tbl_commission (purchase_id, kind) WHERE kind IN ('referral', 'revenue_share');
CREATE UNIQUE INDEX IF NOT EXISTS uq_commission_reverses
    ON public.tbl_commission (reverses_commission_id) WHERE reverses_commission_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_commission_usr_status ON public.tbl_commission (usr_id, status);
CREATE INDEX IF NOT EXISTS idx_commission_status_hold ON public.tbl_commission (status, hold_until);
CREATE INDEX IF NOT EXISTS idx_commission_payout ON public.tbl_commission (payout_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_payout_batch_user ON public.tbl_payout (batch_id, usr_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_payout_reference
    ON public.tbl_payout (mpesa_reference) WHERE mpesa_reference IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_payout_status ON public.tbl_payout (status);
