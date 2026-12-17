-- Live (not merged) branches of a school, by name. Empty array for an unknown school.
CREATE OR REPLACE FUNCTION public.fnc_list_school_branches(p_school_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(public.fnc_school_branch_json(b) ORDER BY b.name, b.branch_id), '[]'::jsonb)
    FROM public.tbl_school_branch b
    WHERE b.school_id = p_school_id AND b.status <> 'merged';
$$ LANGUAGE sql STABLE;
