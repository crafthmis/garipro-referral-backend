-- One school as a JSON array of 0 or 1 element: the school fields, branch_count and its live
-- (not merged) branches. A merged school is returned too (status merged, merged_into) so a client
-- holding an old id can follow it.
CREATE OR REPLACE FUNCTION public.fnc_get_school(p_school_id INTEGER)
RETURNS jsonb AS $$
BEGIN
    RETURN COALESCE((
        SELECT jsonb_agg(public.fnc_school_json(s, (SELECT count(*)::int FROM public.tbl_school_branch b WHERE b.school_id = s.school_id AND b.status <> 'merged'))
            || jsonb_build_object('branches', public.fnc_list_school_branches(s.school_id)))
        FROM public.tbl_school_registry s
        WHERE s.school_id = p_school_id
    ), '[]'::jsonb);
END;
$$ LANGUAGE plpgsql STABLE;
