-- Public check of an invite code hash. Returns {student_first_name, category_code, category_label} for an active
-- unexpired invite, otherwise NULL. Never returns the phone.
CREATE OR REPLACE FUNCTION public.fnc_invite_verify(p_code_hash VARCHAR)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object(
        'student_first_name', split_part(btrim(i.student_name), ' ', 1),
        'category_code', i.category_code,
        'category_label', COALESCE(l.name, i.category_code))
    FROM public.tbl_student_invite i
    LEFT JOIN public.tbl_core_lov_type t ON t.name = 'licence_categories'
    LEFT JOIN public.tbl_core_lov l ON l.lov_type_id = t.lov_type_id AND l.code = i.category_code
    WHERE i.code_hash = p_code_hash AND i.status = 'active' AND i.expires_at > LOCALTIMESTAMP;
$$;
