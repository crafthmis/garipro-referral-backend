-- One application as JSON (the staff Application object of docs/instructor_api.md), NULL when there
-- is none. email, phone and national_id_number leave as ciphertext (the Go db layer decrypts those
-- keys by name); the instructor licence leaves under encrypted_licence_number, which the db layer
-- decrypts AND renames to licence_number (new_school.licence_number is the plain school licence).
-- Storage keys are never part of it. new_school.county is the county CODE, new_school.county_name its current label.
CREATE OR REPLACE FUNCTION public.fnc_instructor_application_json(p_app_id INTEGER)
RETURNS jsonb AS $$
    SELECT jsonb_build_object(
        'application_id', a.app_id,
        'first_name', a.first_name,
        'last_name', a.last_name,
        'email', a.email,
        'phone', a.phone,
        'id_type', lt.code,
        'id_type_name', lt.name,
        'national_id_number', a.national_id_number,
        'encrypted_licence_number', a.licence_number,
        'school_id', a.school_id,
        'school_name', s.name,
        'new_school', CASE WHEN a.new_school_name IS NULL THEN NULL::jsonb ELSE jsonb_build_object(
            'name', a.new_school_name,
            'town', COALESCE(a.new_school_town, ''),
            'county', a.new_school_county,
            'county_name', public.fnc_county_name(a.new_school_county),
            'licence_number', a.new_school_licence_number) END,
        'branch_text', a.branch_text,
        'status', a.status,
        'decision_reason', a.decision_reason,
        'decided_by', a.decided_by,
        'decided_by_name', NULLIF(btrim(d.first_name || ' ' || d.last_name), ''),
        'decided_at', to_char(a.decided_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'linked_usr_id', a.linked_usr_id,
        'files', COALESCE((SELECT jsonb_agg(jsonb_build_object(
                    'file_id', f.file_id, 'kind', f.kind, 'file_name', f.file_name,
                    'mime_type', f.mime_type, 'size_bytes', f.size_bytes) ORDER BY f.file_id)
                FROM public.tbl_instructor_application_file f WHERE f.app_id = a.app_id), '[]'::jsonb),
        'date_created', to_char(a.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'last_updated', to_char(a.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
    FROM public.tbl_instructor_application a
    LEFT JOIN public.tbl_school_registry s ON s.school_id = a.school_id
    LEFT JOIN public.tbl_user d ON d.usr_id = a.decided_by
    LEFT JOIN public.tbl_core_lov lt ON lt.lov_id = a.id_type_id
    WHERE a.app_id = p_app_id;
$$ LANGUAGE sql STABLE;
