-- One application for staff as a JSON array of 0 or 1 element: the Application object plus
-- edits [{edited_by, edited_by_name, reason, fields, date_created}] (oldest first) and related
-- [{application_id, status, date_created}] (the OTHER applications with the same national ID).
CREATE OR REPLACE FUNCTION public.fnc_get_instructor_application(p_app_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(public.fnc_instructor_application_json(a.app_id) || jsonb_build_object(
        'edits', COALESCE((SELECT jsonb_agg(jsonb_build_object(
                    'edited_by', e.edited_by,
                    'edited_by_name', NULLIF(btrim(u.first_name || ' ' || u.last_name), ''),
                    'reason', e.reason,
                    'fields', e.fields,
                    'date_created', to_char(e.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) ORDER BY e.edit_id)
                FROM public.tbl_instructor_application_edit e
                LEFT JOIN public.tbl_user u ON u.usr_id = e.edited_by
                WHERE e.app_id = a.app_id), '[]'::jsonb),
        'related', COALESCE((SELECT jsonb_agg(jsonb_build_object(
                    'application_id', o.app_id,
                    'status', o.status,
                    'date_created', to_char(o.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) ORDER BY o.app_id)
                FROM public.tbl_instructor_application o
                WHERE o.national_id_number = a.national_id_number AND o.app_id <> a.app_id), '[]'::jsonb))), '[]'::jsonb)
    FROM public.tbl_instructor_application a
    WHERE a.app_id = p_app_id;
$$ LANGUAGE sql STABLE;
