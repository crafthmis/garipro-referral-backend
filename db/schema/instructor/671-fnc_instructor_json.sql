-- One instructor as JSON (the Instructor object of docs/instructor_api.md), NULL when there is none.
-- school_county is the county CODE of the instructor's school, school_county_name its current label.
-- Encrypted keys as in fnc_instructor_application_json.
CREATE OR REPLACE FUNCTION public.fnc_instructor_json(p_usr_id INTEGER)
RETURNS jsonb AS $$
    SELECT jsonb_build_object(
        'usr_id', u.usr_id,
        'first_name', u.first_name,
        'last_name', u.last_name,
        'email', u.email,
        'phone', u.phone,
        'id_type', lt.code,
        'national_id_number', p.national_id_number,
        'encrypted_licence_number', p.licence_number,
        'school_id', p.school_id,
        'school_name', s.name,
        'school_county', s.county,
        'school_county_name', public.fnc_county_name(s.county),
        'branch_text', p.branch_text,
        'status', p.status,
        'date_created', to_char(p.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'last_updated', to_char(p.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
    FROM public.tbl_instructor_profile p
    JOIN public.tbl_user u ON u.usr_id = p.usr_id
    JOIN public.tbl_school_registry s ON s.school_id = p.school_id
    LEFT JOIN public.tbl_core_lov lt ON lt.lov_id = p.id_type_id
    WHERE p.usr_id = p_usr_id;
$$ LANGUAGE sql STABLE;
