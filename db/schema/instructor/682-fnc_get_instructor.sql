-- One instructor for staff as a JSON array of 0 or 1 element: the Instructor object plus
-- applications (every application linked to the account, newest first, with files), status_events
-- (suspend / reinstate, newest first) and placement_changes (newest first).
CREATE OR REPLACE FUNCTION public.fnc_get_instructor(p_usr_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(public.fnc_instructor_json(p.usr_id) || jsonb_build_object(
        'applications', COALESCE((SELECT jsonb_agg(public.fnc_instructor_application_json(a.app_id) ORDER BY a.app_id DESC)
                FROM public.tbl_instructor_application a WHERE a.linked_usr_id = p.usr_id), '[]'::jsonb),
        'status_events', COALESCE((SELECT jsonb_agg(jsonb_build_object(
                    'action', e.action,
                    'reason', e.reason,
                    'source', e.source,
                    'acted_by', e.acted_by,
                    'acted_by_name', NULLIF(btrim(u.first_name || ' ' || u.last_name), ''),
                    'date_created', to_char(e.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) ORDER BY e.ise_id DESC)
                FROM public.tbl_instructor_status_event e
                LEFT JOIN public.tbl_user u ON u.usr_id = e.acted_by
                WHERE e.usr_id = p.usr_id), '[]'::jsonb),
        'placement_changes', public.fnc_instructor_placement_changes(p.usr_id))), '[]'::jsonb)
    FROM public.tbl_instructor_profile p
    WHERE p.usr_id = p_usr_id;
$$ LANGUAGE sql STABLE;
