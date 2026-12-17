-- One test as a JSON array of 0 or 1 element, with its questions in order.
-- p_staff true: full questions (isCorrect and explanation kept), any status.
-- p_staff false: the student view, published tests only, isCorrect and explanation stripped
--                from every question so the answer never leaves the server before it is graded.
CREATE OR REPLACE FUNCTION public.fnc_get_test_by_id(p_test_id integer, p_staff boolean)
RETURNS jsonb AS $$
BEGIN
    RETURN COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
            'tst_id', t.tst_id,
            'created_by', t.created_by,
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
            'row_version', ((extract(epoch FROM t.last_updated) * 1000000)::bigint)::text,
            'questions', COALESCE((
                SELECT jsonb_agg(jsonb_build_object(
                    'qst_id', q.qst_id,
                    'sort_order', tq.sort_order,
                    'question_type', q.question_type,
                    'name', q.name,
                    'description', q.description,
                    'status', q.status,
                    'metadata', q.metadata,
                    'data', CASE WHEN p_staff THEN q.data
                                 ELSE (q.data - 'explanation') || jsonb_build_object('options', COALESCE((
                                        SELECT jsonb_agg(o - 'isCorrect' ORDER BY pos)
                                        FROM jsonb_array_elements(COALESCE(q.data->'options', '[]'::jsonb)) WITH ORDINALITY AS x(o, pos)
                                      ), '[]'::jsonb))
                            END) ORDER BY tq.sort_order, q.qst_id)
                FROM public.tbl_test_question tq
                JOIN public.tbl_question q ON q.qst_id = tq.qst_id
                WHERE tq.tst_id = t.tst_id), '[]'::jsonb)))
        FROM public.tbl_test t
        WHERE t.tst_id = p_test_id AND t.is_active AND (p_staff OR t.status = 'published')
    ), '[]'::jsonb);
END;
$$ LANGUAGE plpgsql STABLE;
