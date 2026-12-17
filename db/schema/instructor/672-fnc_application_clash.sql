-- Which value of a sign-up already belongs to ANOTHER person: 'licence', 'email', 'phone' or '' (none).
-- p_linked_usr_id is the instructor account of the same person (the one holding the national ID),
-- p_except_app_id the application being edited (NULL for a new one). All values arrive as
-- deterministic ciphertext, so they are compared as stored. Another person is: a profile of another
-- account holding the licence, a user of another account with the email or phone, or a PENDING
-- application of a different national ID with the same licence, email or phone.
CREATE OR REPLACE FUNCTION public.fnc_application_clash(
    p_email TEXT,
    p_phone TEXT,
    p_national_id_number TEXT,
    p_licence_number TEXT,
    p_except_app_id INTEGER,
    p_linked_usr_id INTEGER
) RETURNS TEXT AS $$
BEGIN
    IF p_licence_number IS NOT NULL AND (
        EXISTS (SELECT 1 FROM public.tbl_instructor_profile p
                WHERE p.licence_number = p_licence_number AND p.usr_id IS DISTINCT FROM p_linked_usr_id)
        OR EXISTS (SELECT 1 FROM public.tbl_instructor_application a
                   WHERE a.status = 'pending' AND a.licence_number = p_licence_number
                     AND a.national_id_number <> p_national_id_number AND a.app_id IS DISTINCT FROM p_except_app_id)) THEN
        RETURN 'licence';
    END IF;
    IF p_email IS NOT NULL AND (
        EXISTS (SELECT 1 FROM public.tbl_user u WHERE u.email = p_email AND u.usr_id IS DISTINCT FROM p_linked_usr_id)
        OR EXISTS (SELECT 1 FROM public.tbl_instructor_application a
                   WHERE a.status = 'pending' AND a.email = p_email
                     AND a.national_id_number <> p_national_id_number AND a.app_id IS DISTINCT FROM p_except_app_id)) THEN
        RETURN 'email';
    END IF;
    IF p_phone IS NOT NULL AND (
        EXISTS (SELECT 1 FROM public.tbl_user u WHERE u.phone = p_phone AND u.usr_id IS DISTINCT FROM p_linked_usr_id)
        OR EXISTS (SELECT 1 FROM public.tbl_instructor_application a
                   WHERE a.status = 'pending' AND a.phone = p_phone
                     AND a.national_id_number <> p_national_id_number AND a.app_id IS DISTINCT FROM p_except_app_id)) THEN
        RETURN 'phone';
    END IF;
    RETURN '';
END;
$$ LANGUAGE plpgsql STABLE;
