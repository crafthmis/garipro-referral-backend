-- Staff question list with filters, paging and counts.
--   p_author_id        only this author's questions (NULL = everyone's)
--   p_licence_category A, A_TAXI, B1, B2, C or NULL
--   p_question_type    general | sign | NULL
--   p_status           draft | published | unpublished | NULL
--   p_archived         active (default) | archived | all
--   p_search           ILIKE over name, description, topic, question text and option texts (% _ \ escaped)
--   p_sort_by          date_created | last_updated | name | status ; p_sort_dir asc | desc
-- Reply: {items, total, limit, offset, facets:{status:{draft,published,unpublished}}}; the facets count
-- over author, category, type and archive filters only, so a status chip shows what it would return.
CREATE OR REPLACE FUNCTION public.fnc_get_questions_paginated(
    p_author_id integer,
    p_licence_category text,
    p_question_type text,
    p_status text,
    p_search text,
    p_archived text,
    p_sort_by text,
    p_sort_dir text,
    p_limit integer,
    p_offset integer
) RETURNS jsonb AS $$
DECLARE
    v_search text := NULL;
    v_limit  integer := LEAST(GREATEST(COALESCE(p_limit, 20), 1), 100);
    v_offset integer := GREATEST(COALESCE(p_offset, 0), 0);
    v_result jsonb;
BEGIN
    IF p_search IS NOT NULL AND btrim(p_search) <> '' THEN
        v_search := '%' || replace(replace(replace(btrim(p_search), '\', '\\'), '%', '\%'), '_', '\_') || '%';
    END IF;

    WITH f AS (
        SELECT q.* FROM public.tbl_question q
        WHERE (p_author_id IS NULL OR q.author_id = p_author_id)
          AND (p_licence_category IS NULL OR q.licence_category = p_licence_category)
          AND (p_question_type IS NULL OR q.question_type = p_question_type)
          AND (COALESCE(p_archived, 'active') = 'all'
               OR (COALESCE(p_archived, 'active') = 'archived' AND q.is_archived)
               OR (COALESCE(p_archived, 'active') = 'active' AND NOT q.is_archived))
          AND (v_search IS NULL
               OR q.name ILIKE v_search ESCAPE '\'
               OR q.description ILIKE v_search ESCAPE '\'
               OR COALESCE(q.metadata->>'topic', '') ILIKE v_search ESCAPE '\'
               OR COALESCE(q.data->>'questionText', '') ILIKE v_search ESCAPE '\'
               OR EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(q.data->'options', '[]'::jsonb)) o
                          WHERE COALESCE(o->>'text', '') ILIKE v_search ESCAPE '\'))
    ), fac AS (
        SELECT COALESCE(jsonb_object_agg(s.status, s.n), '{}'::jsonb) AS j
        FROM (SELECT status, COUNT(*)::integer AS n FROM f GROUP BY status) s
    ), sel AS (
        SELECT * FROM f WHERE p_status IS NULL OR f.status = p_status
    ), pg AS (
        SELECT q.*,
               row_number() OVER (ORDER BY
                   CASE WHEN COALESCE(p_sort_by, '') = 'name' AND p_sort_dir = 'asc' THEN lower(q.name) END ASC,
                   CASE WHEN COALESCE(p_sort_by, '') = 'name' AND p_sort_dir IS DISTINCT FROM 'asc' THEN lower(q.name) END DESC,
                   CASE WHEN COALESCE(p_sort_by, '') = 'status' AND p_sort_dir = 'asc' THEN q.status END ASC,
                   CASE WHEN COALESCE(p_sort_by, '') = 'status' AND p_sort_dir IS DISTINCT FROM 'asc' THEN q.status END DESC,
                   CASE WHEN COALESCE(p_sort_by, '') = 'date_created' AND p_sort_dir = 'asc' THEN q.date_created END ASC,
                   CASE WHEN COALESCE(p_sort_by, '') = 'date_created' AND p_sort_dir IS DISTINCT FROM 'asc' THEN q.date_created END DESC,
                   CASE WHEN COALESCE(p_sort_by, '') NOT IN ('name', 'status', 'date_created') AND p_sort_dir = 'asc' THEN q.last_updated END ASC,
                   CASE WHEN COALESCE(p_sort_by, '') NOT IN ('name', 'status', 'date_created') AND p_sort_dir IS DISTINCT FROM 'asc' THEN q.last_updated END DESC,
                   q.qst_id DESC) AS ord
        FROM sel q
        ORDER BY ord
        LIMIT v_limit OFFSET v_offset
    )
    SELECT jsonb_build_object(
        'items', COALESCE((SELECT jsonb_agg(jsonb_build_object(
                   'qst_id', q.qst_id,
                   'author_id', q.author_id,
                   'author_role', q.author_role,
                   'licence_category', q.licence_category,
                   'question_type', q.question_type,
                   'name', q.name,
                   'description', q.description,
                   'data', q.data,
                   'metadata', q.metadata,
                   'status', q.status,
                   'is_archived', q.is_archived,
                   'archived_at', to_char(q.archived_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                   'tests_count', (SELECT COUNT(*) FROM public.tbl_test_question tq
                                   JOIN public.tbl_test t ON t.tst_id = tq.tst_id AND t.is_active
                                   WHERE tq.qst_id = q.qst_id),
                   'answers_count', (SELECT COUNT(*) FROM public.tbl_student_answer sa WHERE sa.qst_id = q.qst_id),
                   'date_created', to_char(q.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                   'last_updated', to_char(q.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                   'row_version', ((extract(epoch FROM q.last_updated) * 1000000)::bigint)::text) ORDER BY q.ord)
                   FROM pg q), '[]'::jsonb),
        'total', (SELECT COUNT(*) FROM sel),
        'limit', v_limit,
        'offset', v_offset,
        'facets', jsonb_build_object('status', (SELECT j FROM fac)))
    INTO v_result;

    RETURN v_result;
END;
$$ LANGUAGE plpgsql STABLE;
