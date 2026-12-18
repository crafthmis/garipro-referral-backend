-- Append-only guards (R4): tbl_commission and tbl_payout rows are never deleted, and a paid row is never changed.
-- Both raise SQLSTATE P0409 (conflict). Idempotent.
CREATE OR REPLACE FUNCTION public.fnc_commission_guard_delete()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'append_only' USING ERRCODE = 'P0409';
END;
$$;

CREATE OR REPLACE FUNCTION public.fnc_commission_guard_update()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.status = 'paid' THEN
        RAISE EXCEPTION 'paid_row_locked' USING ERRCODE = 'P0409';
    END IF;
    RETURN NEW;
END;
$$;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_commission_no_delete') THEN
        CREATE TRIGGER trg_commission_no_delete BEFORE DELETE ON public.tbl_commission
            FOR EACH ROW EXECUTE FUNCTION public.fnc_commission_guard_delete();
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_commission_paid_locked') THEN
        CREATE TRIGGER trg_commission_paid_locked BEFORE UPDATE ON public.tbl_commission
            FOR EACH ROW EXECUTE FUNCTION public.fnc_commission_guard_update();
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_payout_no_delete') THEN
        CREATE TRIGGER trg_payout_no_delete BEFORE DELETE ON public.tbl_payout
            FOR EACH ROW EXECUTE FUNCTION public.fnc_commission_guard_delete();
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'trg_payout_paid_locked') THEN
        CREATE TRIGGER trg_payout_paid_locked BEFORE UPDATE ON public.tbl_payout
            FOR EACH ROW EXECUTE FUNCTION public.fnc_commission_guard_update();
    END IF;
END $$;
