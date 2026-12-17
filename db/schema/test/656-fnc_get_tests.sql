-- Test list. p_published_only true is the student view. Filters are optional (NULL = any).
-- Reply: {items:[test without questions], total, limit, offset}.
CREATE OR REPLACE FUNCTION public.fnc_get_tests(
    p_licence_category text,
    p_test_type text,
    p_lesson_id integer,
    p_status text,
    p_published_only boolean,
    p_limit integer,
    p_offset integer
) RETURNS jsonb AS $$
DECLARE
    v_limit  integer := LEAST(GREATEST(COALESCE(p_limit, 20), 1), 100);
    v_offset integer := GREATEST(COALESCE(p_offset, 0), 0);
BEGIN
    RETURN (
        WITH f AS (
            SELECT t.* FROM public.tbl_test t
            WHERE t.is_active
              AND (p_licence_category IS NULL OR t.licence_category = p_licence_category)
              AND (p_test_type IS NULL OR t.test_type = p_test_type)
              AND (p_lesson_id IS NULL OR t.lesson_id = p_lesson_id)
              AND (p_status IS NULL OR t.status = p_status)
              AND (NOT COALESCE(p_published_only, FALSE) OR t.status = 'published')
        ), pg AS (
            SELECT * FROM f ORDER BY date_created DESC, tst_id DESC LIMIT v_limit OFFSET v_offset
        )
        SELECT jsonb_build_object(
            'items', COALESCE((SELECT jsonb_agg(jsonb_build_object(
                'tst_id', t.tst_id,
                'licence_category', t.licence_category,
                'test_type', t.test_type,
                'lesson_id', t.lesson_id,
                'title', t.title,
                'description', t.description,
                'time_limit_minutes', t.time_limit_minutes,
                'pass_mark', t.pass_mark,
                'status', t.status,
                'question_count', (SELECT COUNT(*) FROM public.tbl_test_question tq WHERE tq.tst_id = t.tst_id),
                'date_created', to_char(t.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                'last_updated', to_char(t.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                'row_version', ((extract(epoch FROM t.last_updated) * 1000000)::bigint)::text)
                ORDER BY t.date_created DESC, t.tst_id DESC) FROM pg t), '[]'::jsonb),
            'total', (SELECT COUNT(*) FROM f),
            'limit', v_limit,
            'offset', v_offset)
    );
END;
$$ LANGUAGE plpgsql STABLE;
