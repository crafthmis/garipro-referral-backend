-- Staff list of school branches (with the school name), newest first. p_status NULL or '' = all.
-- Returns {items, total, limit, offset}. P0422 invalid_status for an unknown status.
CREATE OR REPLACE FUNCTION public.fnc_list_branches_for_review(p_status TEXT, p_limit INTEGER, p_offset INTEGER)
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
    SELECT count(*)::int INTO v_total FROM public.tbl_school_branch b WHERE v_status IS NULL OR b.status = v_status;
    SELECT COALESCE(jsonb_agg(public.fnc_school_branch_json(t.b) || jsonb_build_object('school_name', t.school_name)
                              ORDER BY (t.b).date_created DESC, (t.b).branch_id DESC), '[]'::jsonb) INTO v_items
    FROM (
        SELECT b, s.name AS school_name
        FROM public.tbl_school_branch b
        JOIN public.tbl_school_registry s ON s.school_id = b.school_id
        WHERE v_status IS NULL OR b.status = v_status
        ORDER BY b.date_created DESC, b.branch_id DESC
        LIMIT v_limit OFFSET v_offset
    ) t;
    RETURN jsonb_build_object('items', v_items, 'total', v_total, 'limit', COALESCE(v_limit, 0), 'offset', v_offset);
END;
$$ LANGUAGE plpgsql STABLE;
