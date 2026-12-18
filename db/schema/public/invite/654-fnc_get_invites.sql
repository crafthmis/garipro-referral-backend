-- Every invite for staff, newest first. Same keys as fnc_get_my_invites plus instructor_id and instructor_name.
-- p_status filters on the derived status; p_instructor_id NULL = all instructors; p_limit defaults 50, max 200.
CREATE OR REPLACE FUNCTION public.fnc_get_invites(
    p_status VARCHAR, p_instructor_id INTEGER, p_limit INTEGER, p_offset INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT COALESCE(jsonb_agg(x.j ORDER BY x.date_created DESC, x.invite_id DESC), '[]'::jsonb)
    FROM (
        SELECT i.invite_id, i.date_created, jsonb_build_object(
            'invite_id', i.invite_id,
            'instructor_id', i.instructor_usr_id,
            'instructor_name', btrim(u.first_name || ' ' || u.last_name),
            'student_name', i.student_name,
            'student_phone', i.student_phone,
            'category_code', i.category_code,
            'category_label', COALESCE(l.name, i.category_code),
            'status', CASE WHEN i.status = 'active' AND i.expires_at <= LOCALTIMESTAMP THEN 'expired' ELSE i.status END,
            'expires_at', to_char(i.expires_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'used_at', to_char(i.used_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'purchase_id', i.purchase_id,
            'date_created', to_char(i.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) AS j
        FROM public.tbl_student_invite i
        JOIN public.tbl_user u ON u.usr_id = i.instructor_usr_id
        LEFT JOIN public.tbl_core_lov_type t ON t.name = 'licence_categories'
        LEFT JOIN public.tbl_core_lov l ON l.lov_type_id = t.lov_type_id AND l.code = i.category_code
        WHERE (p_instructor_id IS NULL OR i.instructor_usr_id = p_instructor_id)
          AND (COALESCE(p_status, '') = ''
               OR p_status = CASE WHEN i.status = 'active' AND i.expires_at <= LOCALTIMESTAMP THEN 'expired' ELSE i.status END)
        ORDER BY i.date_created DESC, i.invite_id DESC
        LIMIT CASE WHEN COALESCE(p_limit, 0) < 1 THEN 50 WHEN p_limit > 200 THEN 200 ELSE p_limit END
        OFFSET GREATEST(COALESCE(p_offset, 0), 0)
    ) x;
$$;
