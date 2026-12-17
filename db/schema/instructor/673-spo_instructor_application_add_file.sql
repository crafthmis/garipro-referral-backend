-- Adds one file to a PENDING application (files are never replaced or deleted: one per kind).
-- The kind is the code of an enabled value of the application_documents list; its metadata decides
-- the allowed formats, image-only and the largest size (max_bytes).
-- Errors: P0404 application_not_found; P0409 application_not_pending, file_exists; P0422 invalid_kind,
-- photo_must_be_image (the document is image-only and the file is not an image; DETAIL = kind),
-- invalid_file (empty, over max_bytes, or a format the document does not accept; DETAIL = kind).
CREATE OR REPLACE PROCEDURE public.spo_instructor_application_add_file(
    IN p_app_id INTEGER,
    IN p_kind TEXT,
    IN p_storage_key TEXT,
    IN p_file_name TEXT,
    IN p_mime_type TEXT,
    IN p_size_bytes BIGINT,
    OUT p_file_id INTEGER
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_status TEXT;
    v_meta JSONB;
    v_image_only BOOLEAN;
    v_mime_ok BOOLEAN;
BEGIN
    SELECT l.metadata INTO v_meta
    FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
    WHERE t.name = 'application_documents' AND l.code = p_kind AND l.enabled;
    IF NOT FOUND THEN RAISE EXCEPTION 'invalid_kind' USING ERRCODE = 'P0422'; END IF;
    IF COALESCE(p_storage_key, '') = '' OR COALESCE(p_file_name, '') = '' OR COALESCE(p_mime_type, '') = ''
       OR COALESCE(p_size_bytes, 0) <= 0 OR p_size_bytes > LEAST(COALESCE((v_meta ->> 'max_bytes')::bigint, 5242880), 5242880) THEN
        RAISE EXCEPTION 'invalid_file' USING ERRCODE = 'P0422', DETAIL = p_kind;
    END IF;
    v_image_only := COALESCE((v_meta ->> 'image_only')::boolean, FALSE);
    IF v_image_only AND p_mime_type NOT IN ('image/jpeg', 'image/png') THEN
        RAISE EXCEPTION 'photo_must_be_image' USING ERRCODE = 'P0422', DETAIL = p_kind;
    END IF;
    v_mime_ok := EXISTS (
        SELECT 1 FROM jsonb_array_elements_text(COALESCE(v_meta -> 'formats', '[]'::jsonb)) f
        WHERE (f = 'jpeg' AND p_mime_type = 'image/jpeg') OR (f = 'png' AND p_mime_type = 'image/png')
           OR (f = 'pdf' AND p_mime_type = 'application/pdf'));
    IF NOT v_mime_ok THEN RAISE EXCEPTION 'invalid_file' USING ERRCODE = 'P0422', DETAIL = p_kind; END IF;
    SELECT status INTO v_status FROM public.tbl_instructor_application WHERE app_id = p_app_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'application_not_found' USING ERRCODE = 'P0404'; END IF;
    IF v_status <> 'pending' THEN RAISE EXCEPTION 'application_not_pending' USING ERRCODE = 'P0409'; END IF;
    IF EXISTS (SELECT 1 FROM public.tbl_instructor_application_file WHERE app_id = p_app_id AND kind = p_kind) THEN
        RAISE EXCEPTION 'file_exists' USING ERRCODE = 'P0409';
    END IF;
    INSERT INTO public.tbl_instructor_application_file (app_id, kind, storage_key, file_name, mime_type, size_bytes, date_created, last_updated)
    VALUES (p_app_id, p_kind, p_storage_key, p_file_name, p_mime_type, p_size_bytes, LOCALTIMESTAMP, LOCALTIMESTAMP)
    RETURNING file_id INTO p_file_id;
END;
$$;
