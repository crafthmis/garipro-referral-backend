-- Approves a pending application in ONE transaction.
-- The national ID is looked up again: when an instructor profile already holds it, the application is
-- linked to that account (p_linked TRUE) and approval only keeps the files with it (nothing of the
-- account changes). Otherwise the account is created (role instructor, tbl_user_role written by
-- spo_user_create_staff), the school is resolved (an existing school must still be live; a proposed
-- school is created NOW with the new instructor as created_by, or matched when it already exists) and
-- the profile is written. Errors: P0404 application_not_found, school_not_found; P0409
-- application_not_pending, school_merged, licence_taken, contact_taken (DETAIL email | phone),
-- national_id_taken (a concurrent approval of the same person).
CREATE OR REPLACE PROCEDURE public.spo_instructor_application_approve(
    IN p_app_id INTEGER,
    IN p_actor_id INTEGER,
    OUT p_usr_id INTEGER,
    OUT p_linked BOOLEAN
)
LANGUAGE plpgsql
AS $$
DECLARE
    a public.tbl_instructor_application%ROWTYPE;
    v_clash TEXT;
    v_school INTEGER;
    v_school_status TEXT;
    v_existing BOOLEAN;
    v_constraint TEXT;
BEGIN
    SELECT * INTO a FROM public.tbl_instructor_application WHERE app_id = p_app_id FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'application_not_found' USING ERRCODE = 'P0404'; END IF;
    IF a.status <> 'pending' THEN RAISE EXCEPTION 'application_not_pending' USING ERRCODE = 'P0409'; END IF;

    SELECT usr_id INTO p_usr_id FROM public.tbl_instructor_profile WHERE national_id_number = a.national_id_number;
    IF FOUND THEN
        p_linked := TRUE;
        v_school := a.school_id;
    ELSE
        p_linked := FALSE;
        v_clash := public.fnc_application_clash(a.email, a.phone, a.national_id_number, a.licence_number, a.app_id, NULL);
        IF v_clash = 'licence' THEN RAISE EXCEPTION 'licence_taken' USING ERRCODE = 'P0409'; END IF;
        IF v_clash <> '' THEN RAISE EXCEPTION 'contact_taken' USING ERRCODE = 'P0409', DETAIL = v_clash; END IF;

        IF a.school_id IS NOT NULL THEN
            SELECT status INTO v_school_status FROM public.tbl_school_registry WHERE school_id = a.school_id FOR SHARE;
            IF NOT FOUND THEN RAISE EXCEPTION 'school_not_found' USING ERRCODE = 'P0404'; END IF;
            IF v_school_status = 'merged' THEN RAISE EXCEPTION 'school_merged' USING ERRCODE = 'P0409'; END IF;
            v_school := a.school_id;
        END IF;

        CALL public.spo_user_create_staff(a.first_name, a.last_name, a.email, a.phone, 'instructor', p_actor_id, p_usr_id);

        IF v_school IS NULL THEN
            CALL public.spo_school_propose(a.new_school_name, COALESCE(a.new_school_town, ''), a.new_school_county,
                                           a.new_school_licence_number, p_usr_id, v_school, v_existing);
        END IF;

        BEGIN
            INSERT INTO public.tbl_instructor_profile
                (usr_id, national_id_number, id_type_id, licence_number, school_id, branch_text, status, date_created, last_updated)
            VALUES (p_usr_id, a.national_id_number, COALESCE(a.id_type_id, public.fnc_default_id_type_id()), a.licence_number, v_school, a.branch_text, 'active', LOCALTIMESTAMP, LOCALTIMESTAMP);
        EXCEPTION WHEN unique_violation THEN
            GET STACKED DIAGNOSTICS v_constraint = CONSTRAINT_NAME;
            IF v_constraint = 'uq_instructor_profile_licence' THEN
                RAISE EXCEPTION 'licence_taken' USING ERRCODE = 'P0409';
            END IF;
            RAISE EXCEPTION 'national_id_taken' USING ERRCODE = 'P0409';
        END;
    END IF;

    UPDATE public.tbl_instructor_application
       SET status = 'approved', decided_by = p_actor_id, decided_at = LOCALTIMESTAMP, linked_usr_id = p_usr_id,
           school_id = COALESCE(school_id, v_school), last_updated = CURRENT_TIMESTAMP
     WHERE app_id = p_app_id;

    CALL public.spo_audit_log_write('instructor_application_approve', p_actor_id, 'instructor_application', p_app_id,
        jsonb_build_object('app_id', p_app_id, 'usr_id', p_usr_id, 'linked', p_linked));
END;
$$;
