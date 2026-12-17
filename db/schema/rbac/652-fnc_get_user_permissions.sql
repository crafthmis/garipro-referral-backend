-- The permission names a user holds through their roles, as a sorted JSON array. A missing or
-- disabled user holds none.
CREATE OR REPLACE FUNCTION public.fnc_get_user_permissions(p_user_id INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT COALESCE(jsonb_agg(x.name ORDER BY x.name), '[]'::jsonb)
    FROM (
        SELECT DISTINCT p.name
        FROM public.tbl_user u
        JOIN public.tbl_user_role ur ON ur.usr_id = u.usr_id
        JOIN public.tbl_role_permission rp ON rp.role_id = ur.role_id
        JOIN public.tbl_permission p ON p.prm_id = rp.prm_id
        WHERE u.usr_id = p_user_id AND u.enabled
    ) x;
$$;
