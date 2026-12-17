-- The signed-in instructor's own view as a JSON array of 0 or 1 element: the Instructor object plus
-- applications (linked to the account, with files) and placement_changes. No status events.
CREATE OR REPLACE FUNCTION public.fnc_get_my_instructor(p_usr_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(public.fnc_instructor_json(p.usr_id) || jsonb_build_object(
        'applications', COALESCE((SELECT jsonb_agg(public.fnc_instructor_application_json(a.app_id) ORDER BY a.app_id DESC)
                FROM public.tbl_instructor_application a WHERE a.linked_usr_id = p.usr_id), '[]'::jsonb),
        'placement_changes', public.fnc_instructor_placement_changes(p.usr_id))), '[]'::jsonb)
    FROM public.tbl_instructor_profile p
    WHERE p.usr_id = p_usr_id;
$$ LANGUAGE sql STABLE;
