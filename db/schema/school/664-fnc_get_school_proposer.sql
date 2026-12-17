-- Who entered a school: a JSON array of 0 or 1 element {usr_id, role, first_name, email, phone}
-- (the created_by user). Empty when the school or the user does not exist. email and phone leave
-- encrypted; the Go db layer decrypts the keys by name.
CREATE OR REPLACE FUNCTION public.fnc_get_school_proposer(p_school_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(jsonb_build_object(
        'usr_id', u.usr_id,
        'role', u.role,
        'first_name', u.first_name,
        'email', u.email,
        'phone', u.phone)), '[]'::jsonb)
    FROM public.tbl_school_registry s
    JOIN public.tbl_user u ON u.usr_id = s.created_by
    WHERE s.school_id = p_school_id;
$$ LANGUAGE sql STABLE;
