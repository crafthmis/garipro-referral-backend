-- Helpers for the counties list (list type 'counties'; a school or an application stores the county CODE).
-- fnc_county_enabled: TRUE when p_code is the code of an ENABLED counties value (exact match).
-- fnc_county_name: the current name of the county with that code, enabled or not (a county switched off
-- or renamed later still resolves to its label); NULL when the code is not in the list at all.
CREATE OR REPLACE FUNCTION public.fnc_county_enabled(p_code TEXT)
RETURNS BOOLEAN AS $$
    SELECT EXISTS (
        SELECT 1 FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
        WHERE t.name = 'counties' AND l.code = p_code AND l.enabled);
$$ LANGUAGE sql STABLE;

CREATE OR REPLACE FUNCTION public.fnc_county_name(p_code TEXT)
RETURNS TEXT AS $$
    SELECT l.name FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
    WHERE t.name = 'counties' AND l.code = p_code;
$$ LANGUAGE sql STABLE;
