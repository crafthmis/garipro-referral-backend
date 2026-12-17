-- The placement history of an instructor, newest first, as a JSON array:
-- [{old_school_id, old_school_name, new_school_id, new_school_name, old_branch_text, new_branch_text,
--   changed_by, changed_by_name, reason, date_created}]. reason is null when the instructor changed it.
CREATE OR REPLACE FUNCTION public.fnc_instructor_placement_changes(p_usr_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(jsonb_build_object(
        'old_school_id', c.old_school_id,
        'old_school_name', os.name,
        'new_school_id', c.new_school_id,
        'new_school_name', ns.name,
        'old_branch_text', c.old_branch_text,
        'new_branch_text', c.new_branch_text,
        'changed_by', c.changed_by,
        'changed_by_name', NULLIF(btrim(u.first_name || ' ' || u.last_name), ''),
        'reason', c.reason,
        'date_created', to_char(c.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) ORDER BY c.ipc_id DESC), '[]'::jsonb)
    FROM public.tbl_instructor_placement_change c
    LEFT JOIN public.tbl_school_registry os ON os.school_id = c.old_school_id
    LEFT JOIN public.tbl_school_registry ns ON ns.school_id = c.new_school_id
    LEFT JOIN public.tbl_user u ON u.usr_id = c.changed_by
    WHERE c.usr_id = p_usr_id;
$$ LANGUAGE sql STABLE;
