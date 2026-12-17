-- Finds a user by exact email OR phone (both arrive already encrypted from the Go db layer).
-- Returns '{}' when there is none. Passing both NULL matches nothing.
CREATE OR REPLACE FUNCTION public.fnc_get_user_by_identifier(p_email TEXT DEFAULT NULL, p_phone TEXT DEFAULT NULL)
RETURNS jsonb AS $$
DECLARE
    v_result jsonb;
BEGIN
    SELECT jsonb_build_object(
        'user_id', u.usr_id,
        'first_name', u.first_name,
        'last_name', u.last_name,
        'email', u.email,
        'phone', u.phone,
        'role', u.role,
        'enabled', u.enabled,
        'date_created', to_char(u.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'last_updated', to_char(u.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
    ) INTO v_result
    FROM public.tbl_user u
    WHERE (p_email IS NOT NULL AND u.email = p_email)
       OR (p_phone IS NOT NULL AND u.phone = p_phone)
    ORDER BY u.usr_id
    LIMIT 1;

    RETURN COALESCE(v_result, '{}'::jsonb);
END;
$$ LANGUAGE plpgsql;
