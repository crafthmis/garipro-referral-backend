-- Records an instructor application with its files in ONE transaction. The files are already in
-- storage: p_files is a JSON array [{kind, storage_key, file_name, mime_type, size_bytes}]; a kind is
-- the code of an enabled value of the application_documents list, and every document the list marks
-- mandatory must be present.
-- Open sign-up is closed: p_referral_id (the referral of the apply token) is required unless staff add
-- the instructor (p_approve_by NOT NULL). With a referral, the ID type, the ID number and the
-- referral's contacts are taken from the referral (the p_id_type_code, p_national_id_number, p_email and
-- p_phone given for a contact the referral carries are ignored; the contact it lacks comes from the
-- arguments) and the referral becomes 'used' in the same transaction. Without one (staff),
-- p_id_type_code is the code of an enabled identification_documents value (default national_id).
-- The national ID, licence number, email and phone arrive as deterministic ciphertext. When an
-- instructor profile already holds the national ID the application is linked to it (p_linked TRUE).
-- p_approve_by NOT NULL (staff adding an instructor) approves the application at once in the same
-- transaction and returns the account in p_usr_id (NULL otherwise).
-- Errors: P0403 referral_required (no referral and no staff actor, or the referral is not open: used,
-- revoked, locked, expired or unknown); P0422 first_name_required, last_name_required, name_too_long,
-- email_required, phone_required, national_id_required, invalid_id_type, licence_required,
-- school_required, invalid_school_choice, name_required, county_required, name_too_long,
-- town_too_long, licence_number_too_long, branch_text_too_long, files_required
-- (DETAIL = the missing kinds) and the file errors of spo_instructor_application_add_file; P0404
-- school_not_found; P0409 school_merged, licence_taken (another person holds the licence; the owner
-- is never named), contact_taken (DETAIL email | phone) and everything
-- spo_instructor_application_approve raises. SQLSTATE 22023 invalid_county: a new school's county must be the
-- code of an enabled value of the counties list.
CREATE OR REPLACE PROCEDURE public.spo_instructor_application_submit(
    IN p_first_name TEXT,
    IN p_last_name TEXT,
    IN p_email TEXT,
    IN p_phone TEXT,
    IN p_id_type_code TEXT,
    IN p_national_id_number TEXT,
    IN p_instructor_licence_number TEXT,
    IN p_school_id INTEGER,
    IN p_new_school_name TEXT,
    IN p_new_school_town TEXT,
    IN p_new_school_county TEXT,
    IN p_new_school_licence_number TEXT,
    IN p_branch_text TEXT,
    IN p_files JSONB,
    IN p_approve_by INTEGER,
    IN p_referral_id INTEGER,
    OUT p_app_id INTEGER,
    OUT p_linked BOOLEAN,
    OUT p_usr_id INTEGER
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_first TEXT := btrim(COALESCE(p_first_name, ''));
    v_last TEXT := btrim(COALESCE(p_last_name, ''));
    v_branch TEXT := NULLIF(btrim(COALESCE(p_branch_text, '')), '');
    v_ns_name TEXT := NULLIF(btrim(regexp_replace(COALESCE(p_new_school_name, ''), '\s+', ' ', 'g')), '');
    v_ns_town TEXT := btrim(COALESCE(p_new_school_town, ''));
    v_ns_county TEXT := btrim(COALESCE(p_new_school_county, ''));
    v_ns_licence TEXT := NULLIF(btrim(COALESCE(p_new_school_licence_number, '')), '');
    ref public.tbl_instructor_referral%ROWTYPE;
    v_email TEXT := NULLIF(p_email, '');
    v_phone TEXT := NULLIF(p_phone, '');
    v_nid TEXT := NULLIF(p_national_id_number, '');
    v_type_id INTEGER;
    v_linked_usr INTEGER;
    v_clash TEXT;
    v_school_status TEXT;
    v_missing TEXT;
    v_file JSONB;
    v_file_id INTEGER;
    v_ignored BOOLEAN;
BEGIN
    IF p_referral_id IS NOT NULL THEN
        SELECT * INTO ref FROM public.tbl_instructor_referral WHERE referral_id = p_referral_id FOR UPDATE;
        IF NOT FOUND OR ref.status <> 'open' OR ref.expires_at <= LOCALTIMESTAMP THEN
            RAISE EXCEPTION 'referral_required' USING ERRCODE = 'P0403';
        END IF;
        v_type_id := ref.id_type_id;
        v_nid := ref.national_id_number;
        v_email := COALESCE(ref.email, v_email);
        v_phone := COALESCE(ref.phone, v_phone);
    ELSE
        IF p_approve_by IS NULL THEN RAISE EXCEPTION 'referral_required' USING ERRCODE = 'P0403'; END IF;
        SELECT l.lov_id INTO v_type_id
        FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
        WHERE t.name = 'identification_documents' AND l.code = COALESCE(NULLIF(btrim(p_id_type_code), ''), 'national_id') AND l.enabled;
        IF NOT FOUND THEN RAISE EXCEPTION 'invalid_id_type' USING ERRCODE = 'P0422'; END IF;
    END IF;

    IF v_first = '' THEN RAISE EXCEPTION 'first_name_required' USING ERRCODE = 'P0422'; END IF;
    IF v_last = '' THEN RAISE EXCEPTION 'last_name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_first) > 100 OR length(v_last) > 100 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_email IS NULL THEN RAISE EXCEPTION 'email_required' USING ERRCODE = 'P0422'; END IF;
    IF v_phone IS NULL THEN RAISE EXCEPTION 'phone_required' USING ERRCODE = 'P0422'; END IF;
    IF v_nid IS NULL THEN RAISE EXCEPTION 'national_id_required' USING ERRCODE = 'P0422'; END IF;
    IF COALESCE(p_instructor_licence_number, '') = '' THEN RAISE EXCEPTION 'licence_required' USING ERRCODE = 'P0422'; END IF;
    IF v_branch IS NOT NULL AND length(v_branch) > 150 THEN RAISE EXCEPTION 'branch_text_too_long' USING ERRCODE = 'P0422'; END IF;

    IF p_school_id IS NOT NULL AND v_ns_name IS NOT NULL THEN RAISE EXCEPTION 'invalid_school_choice' USING ERRCODE = 'P0422'; END IF;
    IF p_school_id IS NULL AND v_ns_name IS NULL THEN RAISE EXCEPTION 'school_required' USING ERRCODE = 'P0422'; END IF;
    IF v_ns_name IS NOT NULL THEN
        IF length(v_ns_name) > 150 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
        IF public.fnc_normalise_school_name(v_ns_name) = '' THEN RAISE EXCEPTION 'invalid_name' USING ERRCODE = 'P0422'; END IF;
        IF v_ns_county = '' THEN RAISE EXCEPTION 'county_required' USING ERRCODE = 'P0422'; END IF;
        IF NOT public.fnc_county_enabled(v_ns_county) THEN RAISE EXCEPTION 'invalid_county' USING ERRCODE = '22023'; END IF;
        IF length(v_ns_town) > 100 THEN RAISE EXCEPTION 'town_too_long' USING ERRCODE = 'P0422'; END IF;
        IF v_ns_licence IS NOT NULL AND length(v_ns_licence) > 50 THEN RAISE EXCEPTION 'licence_number_too_long' USING ERRCODE = 'P0422'; END IF;
    ELSE
        SELECT status INTO v_school_status FROM public.tbl_school_registry WHERE school_id = p_school_id FOR SHARE;
        IF NOT FOUND THEN RAISE EXCEPTION 'school_not_found' USING ERRCODE = 'P0404'; END IF;
        IF v_school_status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;
    END IF;

    -- The mandatory set is the enabled application_documents values flagged mandatory.
    SELECT string_agg(l.code, ',' ORDER BY l.lov_id) INTO v_missing
    FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
    WHERE t.name = 'application_documents' AND l.enabled AND COALESCE((l.metadata ->> 'mandatory')::boolean, FALSE)
      AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(p_files, '[]'::jsonb)) f WHERE f ->> 'kind' = l.code);
    IF v_missing IS NOT NULL THEN RAISE EXCEPTION 'files_required' USING ERRCODE = 'P0422', DETAIL = v_missing; END IF;

    SELECT usr_id INTO v_linked_usr FROM public.tbl_instructor_profile WHERE national_id_number = v_nid;
    v_clash := public.fnc_application_clash(v_email, v_phone, v_nid, p_instructor_licence_number, NULL, v_linked_usr);
    IF v_clash = 'licence' THEN RAISE EXCEPTION 'licence_taken' USING ERRCODE = 'P0409'; END IF;
    IF v_clash <> '' THEN RAISE EXCEPTION 'contact_taken' USING ERRCODE = 'P0409', DETAIL = v_clash; END IF;

    INSERT INTO public.tbl_instructor_application
        (first_name, last_name, email, phone, national_id_number, id_type_id, licence_number, school_id,
         new_school_name, new_school_town, new_school_county, new_school_licence_number, branch_text,
         status, linked_usr_id, date_created, last_updated)
    VALUES (v_first, v_last, v_email, v_phone, v_nid, v_type_id, p_instructor_licence_number, p_school_id,
            v_ns_name, CASE WHEN v_ns_name IS NULL THEN NULL ELSE v_ns_town END,
            CASE WHEN v_ns_name IS NULL THEN NULL ELSE v_ns_county END, v_ns_licence, v_branch,
            'pending', v_linked_usr, LOCALTIMESTAMP, LOCALTIMESTAMP)
    RETURNING app_id INTO p_app_id;
    p_linked := v_linked_usr IS NOT NULL;

    FOR v_file IN SELECT f FROM jsonb_array_elements(COALESCE(p_files, '[]'::jsonb)) f LOOP
        CALL public.spo_instructor_application_add_file(p_app_id, v_file ->> 'kind', v_file ->> 'storage_key',
            v_file ->> 'file_name', v_file ->> 'mime_type', (v_file ->> 'size_bytes')::bigint, v_file_id);
    END LOOP;

    IF p_referral_id IS NOT NULL THEN
        UPDATE public.tbl_instructor_referral
           SET status = 'used', used_at = LOCALTIMESTAMP, application_id = p_app_id, last_updated = CURRENT_TIMESTAMP
         WHERE referral_id = p_referral_id;
    END IF;

    CALL public.spo_audit_log_write('instructor_application_submit', p_approve_by, 'instructor_application', p_app_id,
        jsonb_build_object('app_id', p_app_id, 'linked', p_linked, 'referral_id', p_referral_id));

    IF p_approve_by IS NOT NULL THEN
        CALL public.spo_instructor_application_approve(p_app_id, p_approve_by, p_usr_id, v_ignored);
    END IF;
END;
$$;

-- The old staff-only wrapper (14 arguments, no ID type, no referral) is gone.
DROP PROCEDURE IF EXISTS public.spo_instructor_application_submit(TEXT, TEXT, TEXT, TEXT, TEXT, TEXT, INTEGER, TEXT, TEXT, TEXT, TEXT, TEXT, JSONB, INTEGER);
