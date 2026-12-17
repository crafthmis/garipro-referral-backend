-- Staff corrects a PENDING application, with a reason (1-500). A NULL argument keeps the stored value;
-- p_branch_given TRUE sets the branch to p_branch_text ('' clears it). The school is changed by
-- p_school_id (existing school; the proposal is dropped) OR p_new_school_* (a proposal; school_id is
-- cleared), never both. Values equal to the stored ones are ignored; no real change is P0422
-- no_change. A changed national ID re-evaluates the link to an existing instructor account, and the
-- licence/contact rules of the submit apply to the new values. The edit row lists the changed field
-- NAMES only (first_name, last_name, email, phone, national_id_number, licence_number, school,
-- branch_text). Errors: P0404 application_not_found, school_not_found; P0409 application_not_pending,
-- school_merged, licence_taken, contact_taken (DETAIL email | phone); P0422 reason_required,
-- reason_too_long, no_change, invalid_school_choice and the validation words of the submit.
CREATE OR REPLACE PROCEDURE public.spo_instructor_application_edit(
    IN p_app_id INTEGER,
    IN p_actor_id INTEGER,
    IN p_reason TEXT,
    IN p_first_name TEXT,
    IN p_last_name TEXT,
    IN p_email TEXT,
    IN p_phone TEXT,
    IN p_national_id_number TEXT,
    IN p_instructor_licence_number TEXT,
    IN p_school_id INTEGER,
    IN p_new_school_name TEXT,
    IN p_new_school_town TEXT,
    IN p_new_school_county TEXT,
    IN p_new_school_licence_number TEXT,
    IN p_branch_text TEXT,
    IN p_branch_given BOOLEAN
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_reason TEXT := btrim(COALESCE(p_reason, ''));
    a public.tbl_instructor_application%ROWTYPE;
    v_first TEXT;
    v_last TEXT;
    v_email TEXT;
    v_phone TEXT;
    v_nid TEXT;
    v_licence TEXT;
    v_school INTEGER;
    v_ns_name TEXT;
    v_ns_town TEXT;
    v_ns_county TEXT;
    v_ns_licence TEXT;
    v_branch TEXT;
    v_fields TEXT[] := ARRAY[]::TEXT[];
    v_school_status TEXT;
    v_linked_usr INTEGER;
    v_clash TEXT;
    v_new_name TEXT := NULLIF(btrim(regexp_replace(COALESCE(p_new_school_name, ''), '\s+', ' ', 'g')), '');
BEGIN
    IF v_reason = '' THEN RAISE EXCEPTION 'reason_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_reason) > 500 THEN RAISE EXCEPTION 'reason_too_long' USING ERRCODE = 'P0422'; END IF;

    SELECT * INTO a FROM public.tbl_instructor_application WHERE app_id = p_app_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'application_not_found' USING ERRCODE = 'P0404'; END IF;
    IF a.status <> 'pending' THEN RAISE EXCEPTION 'application_not_pending' USING ERRCODE = 'P0409'; END IF;

    v_first := CASE WHEN p_first_name IS NULL THEN a.first_name ELSE btrim(p_first_name) END;
    v_last := CASE WHEN p_last_name IS NULL THEN a.last_name ELSE btrim(p_last_name) END;
    v_email := COALESCE(p_email, a.email);
    v_phone := COALESCE(p_phone, a.phone);
    v_nid := COALESCE(p_national_id_number, a.national_id_number);
    v_licence := COALESCE(p_instructor_licence_number, a.licence_number);
    IF v_first = '' THEN RAISE EXCEPTION 'first_name_required' USING ERRCODE = 'P0422'; END IF;
    IF v_last = '' THEN RAISE EXCEPTION 'last_name_required' USING ERRCODE = 'P0422'; END IF;
    IF length(v_first) > 100 OR length(v_last) > 100 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
    IF v_email = '' THEN RAISE EXCEPTION 'email_required' USING ERRCODE = 'P0422'; END IF;
    IF v_phone = '' THEN RAISE EXCEPTION 'phone_required' USING ERRCODE = 'P0422'; END IF;
    IF v_nid = '' THEN RAISE EXCEPTION 'national_id_required' USING ERRCODE = 'P0422'; END IF;
    IF v_licence = '' THEN RAISE EXCEPTION 'licence_required' USING ERRCODE = 'P0422'; END IF;

    IF v_first IS DISTINCT FROM a.first_name THEN v_fields := array_append(v_fields, 'first_name'); END IF;
    IF v_last IS DISTINCT FROM a.last_name THEN v_fields := array_append(v_fields, 'last_name'); END IF;
    IF v_email IS DISTINCT FROM a.email THEN v_fields := array_append(v_fields, 'email'); END IF;
    IF v_phone IS DISTINCT FROM a.phone THEN v_fields := array_append(v_fields, 'phone'); END IF;
    IF v_nid IS DISTINCT FROM a.national_id_number THEN v_fields := array_append(v_fields, 'national_id_number'); END IF;
    IF v_licence IS DISTINCT FROM a.licence_number THEN v_fields := array_append(v_fields, 'licence_number'); END IF;

    v_school := a.school_id;
    v_ns_name := a.new_school_name;
    v_ns_town := a.new_school_town;
    v_ns_county := a.new_school_county;
    v_ns_licence := a.new_school_licence_number;
    IF p_school_id IS NOT NULL AND v_new_name IS NOT NULL THEN RAISE EXCEPTION 'invalid_school_choice' USING ERRCODE = 'P0422'; END IF;
    IF p_school_id IS NOT NULL THEN
        SELECT status INTO v_school_status FROM public.tbl_school_registry WHERE school_id = p_school_id FOR SHARE;
        IF NOT FOUND THEN RAISE EXCEPTION 'school_not_found' USING ERRCODE = 'P0404'; END IF;
        IF v_school_status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;
        IF p_school_id IS DISTINCT FROM a.school_id OR a.new_school_name IS NOT NULL THEN
            v_fields := array_append(v_fields, 'school');
            v_school := p_school_id;
            v_ns_name := NULL; v_ns_town := NULL; v_ns_county := NULL; v_ns_licence := NULL;
        END IF;
    ELSIF v_new_name IS NOT NULL THEN
        v_ns_town := btrim(COALESCE(p_new_school_town, ''));
        v_ns_county := btrim(COALESCE(p_new_school_county, ''));
        v_ns_licence := NULLIF(btrim(COALESCE(p_new_school_licence_number, '')), '');
        IF length(v_new_name) > 150 THEN RAISE EXCEPTION 'name_too_long' USING ERRCODE = 'P0422'; END IF;
        IF public.fnc_normalise_school_name(v_new_name) = '' THEN RAISE EXCEPTION 'invalid_name' USING ERRCODE = 'P0422'; END IF;
        IF v_ns_county = '' THEN RAISE EXCEPTION 'county_required' USING ERRCODE = 'P0422'; END IF;
        IF v_ns_county IS DISTINCT FROM a.new_school_county AND NOT public.fnc_county_enabled(v_ns_county) THEN RAISE EXCEPTION 'invalid_county' USING ERRCODE = '22023'; END IF;
        IF length(v_ns_town) > 100 THEN RAISE EXCEPTION 'town_too_long' USING ERRCODE = 'P0422'; END IF;
        IF v_ns_licence IS NOT NULL AND length(v_ns_licence) > 50 THEN RAISE EXCEPTION 'licence_number_too_long' USING ERRCODE = 'P0422'; END IF;
        IF a.school_id IS NOT NULL OR v_new_name IS DISTINCT FROM a.new_school_name
           OR v_ns_town IS DISTINCT FROM COALESCE(a.new_school_town, '') OR v_ns_county IS DISTINCT FROM a.new_school_county
           OR v_ns_licence IS DISTINCT FROM a.new_school_licence_number THEN
            v_fields := array_append(v_fields, 'school');
            v_school := NULL;
            v_ns_name := v_new_name;
        END IF;
    END IF;

    v_branch := a.branch_text;
    IF COALESCE(p_branch_given, FALSE) THEN
        v_branch := NULLIF(btrim(COALESCE(p_branch_text, '')), '');
        IF v_branch IS NOT NULL AND length(v_branch) > 150 THEN RAISE EXCEPTION 'branch_text_too_long' USING ERRCODE = 'P0422'; END IF;
        IF v_branch IS DISTINCT FROM a.branch_text THEN v_fields := array_append(v_fields, 'branch_text'); END IF;
    END IF;

    IF cardinality(v_fields) = 0 THEN RAISE EXCEPTION 'no_change' USING ERRCODE = 'P0422'; END IF;

    SELECT usr_id INTO v_linked_usr FROM public.tbl_instructor_profile WHERE national_id_number = v_nid;
    v_clash := public.fnc_application_clash(v_email, v_phone, v_nid, v_licence, p_app_id, v_linked_usr);
    IF v_clash = 'licence' THEN RAISE EXCEPTION 'licence_taken' USING ERRCODE = 'P0409'; END IF;
    IF v_clash <> '' THEN RAISE EXCEPTION 'contact_taken' USING ERRCODE = 'P0409', DETAIL = v_clash; END IF;

    UPDATE public.tbl_instructor_application
       SET first_name = v_first, last_name = v_last, email = v_email, phone = v_phone,
           national_id_number = v_nid, licence_number = v_licence, school_id = v_school,
           new_school_name = v_ns_name, new_school_town = v_ns_town, new_school_county = v_ns_county,
           new_school_licence_number = v_ns_licence, branch_text = v_branch, linked_usr_id = v_linked_usr,
           last_updated = CURRENT_TIMESTAMP
     WHERE app_id = p_app_id;

    INSERT INTO public.tbl_instructor_application_edit (app_id, edited_by, reason, fields, date_created, last_updated)
    VALUES (p_app_id, p_actor_id, v_reason, to_jsonb(v_fields), LOCALTIMESTAMP, LOCALTIMESTAMP);

    CALL public.spo_audit_log_write('instructor_application_edit', p_actor_id, 'instructor_application', p_app_id,
        jsonb_build_object('app_id', p_app_id, 'fields', to_jsonb(v_fields)));
END;
$$;
