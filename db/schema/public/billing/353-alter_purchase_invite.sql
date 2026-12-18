-- The invite and school a purchase was attributed to (R3), set by spo_purchase_start. Both NULL for a purchase
-- without an invite.
ALTER TABLE public.tbl_purchase ADD COLUMN IF NOT EXISTS invite_id BIGINT NULL;
ALTER TABLE public.tbl_purchase ADD COLUMN IF NOT EXISTS school_id INTEGER NULL;
