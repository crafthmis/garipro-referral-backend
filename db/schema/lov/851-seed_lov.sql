-- Seed of the two lists of values. Idempotent: existing rows are left as an admin edited them.
INSERT INTO public.tbl_core_lov_type (name, description) VALUES
    ('identification_documents', 'ID types accepted for an instructor (the number must match the pattern)'),
    ('application_documents',    'Files requested in an instructor application')
ON CONFLICT (name) DO NOTHING;

INSERT INTO public.tbl_core_lov (lov_type_id, code, name, description, enabled, metadata)
SELECT t.lov_type_id, v.code, v.name, v.description, TRUE, v.metadata::jsonb
FROM public.tbl_core_lov_type t
JOIN (VALUES
    ('identification_documents', 'national_id', 'National ID',  NULL::text, '{"pattern": "^[A-Z0-9]{5,20}$", "hint": "5 to 20 letters or digits"}'),
    ('identification_documents', 'passport',    'Passport',     NULL::text, '{"pattern": "^[A-Z0-9]{6,15}$", "hint": "6 to 15 letters or digits"}'),
    ('identification_documents', 'alien_id',    'Alien ID',     NULL::text, '{"pattern": "^[A-Z0-9]{5,20}$", "hint": "5 to 20 letters or digits"}'),
    ('application_documents',    'id_front',    'ID front',     NULL::text, '{"mandatory": true, "image_only": false, "max_bytes": 5242880, "formats": ["jpeg", "png", "pdf"]}'),
    ('application_documents',    'id_back',     'ID back',      NULL::text, '{"mandatory": true, "image_only": false, "max_bytes": 5242880, "formats": ["jpeg", "png", "pdf"]}'),
    ('application_documents',    'licence',     'Instructor licence', NULL::text, '{"mandatory": true, "image_only": false, "max_bytes": 5242880, "formats": ["jpeg", "png", "pdf"]}'),
    ('application_documents',    'photo',       'Photo',        NULL::text, '{"mandatory": true, "image_only": true, "max_bytes": 5242880, "formats": ["jpeg", "png"]}')
) AS v(type_name, code, name, description, metadata) ON v.type_name = t.name
ORDER BY CASE v.code WHEN 'national_id' THEN 1 WHEN 'passport' THEN 2 WHEN 'alien_id' THEN 3 WHEN 'id_front' THEN 4 WHEN 'id_back' THEN 5 WHEN 'licence' THEN 6 ELSE 7 END
ON CONFLICT (lov_type_id, code) DO NOTHING;

-- Applications and profiles that existed before the ID types are National ID (see instructor/413).
UPDATE public.tbl_instructor_application
   SET id_type_id = (SELECT l.lov_id FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
                     WHERE t.name = 'identification_documents' AND l.code = 'national_id')
 WHERE id_type_id IS NULL;
UPDATE public.tbl_instructor_profile
   SET id_type_id = (SELECT l.lov_id FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
                     WHERE t.name = 'identification_documents' AND l.code = 'national_id')
 WHERE id_type_id IS NULL;

-- The counties list: the 47 official Kenyan counties. The code (001-047) is the stable key a school or an
-- application stores in its county column; the name is what people see. Editable through lov.manage
-- (rename, switch off, add). Names and codes copied from the LMS seed 870-seed_ntsa_lovs.sql.
-- metadata: {display_name, sort_order}. Idempotent: existing rows are left as an admin edited them.
INSERT INTO public.tbl_core_lov_type (name, description) VALUES
    ('counties', 'The 47 counties of Kenya (a school or an application stores the code)')
ON CONFLICT (name) DO NOTHING;

INSERT INTO public.tbl_core_lov (lov_type_id, code, name, description, enabled, metadata)
SELECT t.lov_type_id, v.code, v.name, NULL, TRUE,
       jsonb_build_object('display_name', v.name, 'sort_order', v.sort_order)
FROM public.tbl_core_lov_type t
JOIN (VALUES
    ('001', 'Mombasa', 1),
    ('002', 'Kwale', 2),
    ('003', 'Kilifi', 3),
    ('004', 'Tana River', 4),
    ('005', 'Lamu', 5),
    ('006', 'Taita-Taveta', 6),
    ('007', 'Garissa', 7),
    ('008', 'Wajir', 8),
    ('009', 'Mandera', 9),
    ('010', 'Marsabit', 10),
    ('011', 'Isiolo', 11),
    ('012', 'Meru', 12),
    ('013', 'Tharaka-Nithi', 13),
    ('014', 'Embu', 14),
    ('015', 'Kitui', 15),
    ('016', 'Machakos', 16),
    ('017', 'Makueni', 17),
    ('018', 'Nyandarua', 18),
    ('019', 'Nyeri', 19),
    ('020', 'Kirinyaga', 20),
    ('021', 'Murang''a', 21),
    ('022', 'Kiambu', 22),
    ('023', 'Turkana', 23),
    ('024', 'West Pokot', 24),
    ('025', 'Samburu', 25),
    ('026', 'Trans Nzoia', 26),
    ('027', 'Uasin Gishu', 27),
    ('028', 'Elgeyo-Marakwet', 28),
    ('029', 'Nandi', 29),
    ('030', 'Baringo', 30),
    ('031', 'Laikipia', 31),
    ('032', 'Nakuru', 32),
    ('033', 'Narok', 33),
    ('034', 'Kajiado', 34),
    ('035', 'Kericho', 35),
    ('036', 'Bomet', 36),
    ('037', 'Kakamega', 37),
    ('038', 'Vihiga', 38),
    ('039', 'Bungoma', 39),
    ('040', 'Busia', 40),
    ('041', 'Siaya', 41),
    ('042', 'Kisumu', 42),
    ('043', 'Homa Bay', 43),
    ('044', 'Migori', 44),
    ('045', 'Kisii', 45),
    ('046', 'Nyamira', 46),
    ('047', 'Nairobi', 47)
) AS v(code, name, sort_order) ON t.name = 'counties'
ORDER BY v.sort_order
ON CONFLICT (lov_type_id, code) DO NOTHING;

-- Licence categories a student can buy (R2). Codes are lower case because chk_core_lov_code allows only [a-z0-9_].
-- metadata: {display_name, sort_order}. Idempotent: existing rows are left as an admin edited them.
INSERT INTO public.tbl_core_lov_type (name, description) VALUES
    ('licence_categories', 'Driving licence categories a student can buy (the purchase stores the code)')
ON CONFLICT (name) DO NOTHING;

INSERT INTO public.tbl_core_lov (lov_type_id, code, name, description, enabled, metadata)
SELECT t.lov_type_id, v.code, v.name, NULL, TRUE,
       jsonb_build_object('display_name', v.name, 'sort_order', v.sort_order)
FROM public.tbl_core_lov_type t
JOIN (VALUES
    ('a',      'Class A',      1),
    ('a_taxi', 'Class A taxi', 2),
    ('b1',     'Class B1',     3),
    ('b2',     'Class B2',     4),
    ('c',      'Class C',      5)
) AS v(code, name, sort_order) ON t.name = 'licence_categories'
ORDER BY v.sort_order
ON CONFLICT (lov_type_id, code) DO NOTHING;
