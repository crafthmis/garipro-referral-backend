-- The value of a setting, or NULL when the key is not set.
CREATE OR REPLACE FUNCTION public.fnc_get_setting(p_key VARCHAR)
RETURNS VARCHAR
LANGUAGE sql
STABLE
AS $$
    SELECT s.setting_value FROM public.tbl_setting s WHERE s.setting_key = p_key;
$$;
