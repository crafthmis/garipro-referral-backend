-- One question as a JSON array of 0 or 1 element (staff view: includes isCorrect and explanation).
CREATE OR REPLACE FUNCTION public.fnc_get_question_by_id(p_question_id INTEGER)
RETURNS jsonb AS $$
BEGIN
    RETURN COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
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
            'published_at', to_char(q.published_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'is_archived', q.is_archived,
            'archived_at', to_char(q.archived_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'updated_by', q.updated_by,
            'date_created', to_char(q.date_created, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'last_updated', to_char(q.last_updated, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
            'row_version', ((extract(epoch FROM q.last_updated) * 1000000)::bigint)::text))
        FROM public.tbl_question q
        WHERE q.qst_id = p_question_id
    ), '[]'::jsonb);
END;
$$ LANGUAGE plpgsql STABLE;
