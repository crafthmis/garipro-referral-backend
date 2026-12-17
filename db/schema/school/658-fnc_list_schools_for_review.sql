-- Staff list of schools with branch counts, newest first. p_status NULL or '' = all statuses.
-- Returns {items, total, limit, offset}. P0422 invalid_status for an unknown status.
CREATE OR REPLACE FUNCTION public.fnc_list_schools_for_review(p_status TEXT, p_limit INTEGER, p_offset INTEGER)
RETURNS jsonb AS $$
DECLARE
    v_status TEXT := NULLIF(btrim(COALESCE(p_status, '')), '');
    v_limit INTEGER := CASE WHEN p_limit = 0 THEN NULL ELSE LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200) END; -- 0 = no limit
    v_offset INTEGER := GREATEST(COALESCE(p_offset, 0), 0);
    v_items jsonb;
    v_total INTEGER;
BEGIN
    IF v_status IS NOT NULL AND v_status NOT IN ('unverified', 'verified', 'merged') THEN
        RAISE EXCEPTION 'invalid_status' USING ERRCODE = 'P0422';
    END IF;
    SELECT count(*)::int INTO v_total FROM public.tbl_school_registry s WHERE v_status IS NULL OR s.status = v_status;
    SELECT COALESCE(jsonb_agg(public.fnc_school_json(t.s, t.branch_count) ORDER BY (t.s).date_created DESC, (t.s).school_id DESC), '[]'::jsonb) INTO v_items
    FROM (
        SELECT s, (SELECT count(*)::int FROM public.tbl_school_branch b WHERE b.school_id = s.school_id AND b.status <> 'merged') AS branch_count
        FROM public.tbl_school_registry s
        WHERE v_status IS NULL OR s.status = v_status
        ORDER BY s.date_created DESC, s.school_id DESC
        LIMIT v_limit OFFSET v_offset
    ) t;
    RETURN jsonb_build_object('items', v_items, 'total', v_total, 'limit', COALESCE(v_limit, 0), 'offset', v_offset);
END;
$$ LANGUAGE plpgsql STABLE;
