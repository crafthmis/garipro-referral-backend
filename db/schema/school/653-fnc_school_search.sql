-- Fuzzy school search for the sign-up picker. A query under 2 characters (after normalising) finds
-- nothing. Matches by substring (ILIKE) or trigram similarity; verified schools first, then the
-- closest, then by name. Never returns merged schools. At most 50 rows. p_county is a county CODE (exact match).
CREATE OR REPLACE FUNCTION public.fnc_school_search(p_q TEXT, p_county TEXT, p_limit INTEGER)
RETURNS jsonb AS $$
DECLARE
    v_q TEXT := public.fnc_normalise_school_name(p_q);
    v_limit INTEGER := LEAST(GREATEST(COALESCE(p_limit, 20), 1), 50);
    v_county TEXT := NULLIF(btrim(COALESCE(p_county, '')), '');
    v_like TEXT;
BEGIN
    IF length(v_q) < 2 THEN
        RETURN '[]'::jsonb;
    END IF;
    v_like := '%' || replace(replace(replace(v_q, '\', '\\'), '%', '\%'), '_', '\_') || '%';
    RETURN COALESCE((
        SELECT jsonb_agg(public.fnc_school_json(t.s, t.branch_count) ORDER BY t.rank_verified, t.sim DESC, (t.s).name)
        FROM (
            SELECT s,
                   (SELECT count(*)::int FROM public.tbl_school_branch b WHERE b.school_id = s.school_id AND b.status <> 'merged') AS branch_count,
                   CASE WHEN s.status = 'verified' THEN 0 ELSE 1 END AS rank_verified,
                   similarity(s.normalised_name, v_q) AS sim
            FROM public.tbl_school_registry s
            WHERE s.status <> 'merged'
              AND (v_county IS NULL OR s.county = v_county)
              AND (s.normalised_name ILIKE v_like ESCAPE '\' OR similarity(s.normalised_name, v_q) > 0.3)
            ORDER BY rank_verified, sim DESC, s.name
            LIMIT v_limit
        ) t
    ), '[]'::jsonb);
END;
$$ LANGUAGE plpgsql STABLE;
