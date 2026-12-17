-- county is the county CODE of the counties list; county_name is its current label (looked up on every call; NULL when the code is not in the list; a switched off or renamed county still resolves).
-- JSON shape helpers shared by the school functions.
CREATE OR REPLACE FUNCTION public.fnc_school_json(p_school public.tbl_school_registry, p_branch_count INTEGER DEFAULT NULL)
RETURNS jsonb AS $$
    SELECT jsonb_build_object(
        'school_id', p_school.school_id,
        'name', p_school.name,
        'town', p_school.town,
        'county', p_school.county,
        'county_name', public.fnc_county_name(p_school.county),
        'licence_number', p_school.licence_number,
        'status', p_school.status,
        'merged_into', p_school.merged_into,
        'created_by', p_school.created_by,
        'date_created', to_char(p_school.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'last_updated', to_char(p_school.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
        || CASE WHEN p_branch_count IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('branch_count', p_branch_count) END;
$$ LANGUAGE sql STABLE;

CREATE OR REPLACE FUNCTION public.fnc_school_branch_json(p_branch public.tbl_school_branch)
RETURNS jsonb AS $$
    SELECT jsonb_build_object(
        'branch_id', p_branch.branch_id,
        'school_id', p_branch.school_id,
        'name', p_branch.name,
        'town', p_branch.town,
        'county', p_branch.county,
        'status', p_branch.status,
        'merged_into', p_branch.merged_into,
        'created_by', p_branch.created_by,
        'date_created', to_char(p_branch.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'last_updated', to_char(p_branch.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));
$$ LANGUAGE sql IMMUTABLE;
