-- Who referred the student and who created the content (R4). Both stay NULL until the invite (R3) and
-- content (R3b) work sets them; a purchase without them writes no commission row.
ALTER TABLE public.tbl_purchase ADD COLUMN IF NOT EXISTS referrer_usr_id INTEGER NULL;
ALTER TABLE public.tbl_purchase ADD COLUMN IF NOT EXISTS creator_usr_id INTEGER NULL;
