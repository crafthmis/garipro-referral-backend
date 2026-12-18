-- Roles, the permission catalogue (docs/instructor_api.md) and their links. Idempotent.
INSERT INTO public.tbl_role (name, description) VALUES
    ('student',         'Student who pays for a licence category'),
    ('instructor',      'Driving instructor who invites students'),
    ('content_creator', 'Staff who manage schools, applications and instructors'),
    ('admin',           'Administrator: every permission')
ON CONFLICT (name) DO NOTHING;

INSERT INTO public.tbl_permission (name, resource, action, description) VALUES
    ('schools.create',                  'schools',      'create',                  'Add a school'),
    ('schools.verify',                  'schools',      'verify',                  'List and verify schools'),
    ('schools.edit',                    'schools',      'edit',                    'Edit a school'),
    ('schools.merge',                   'schools',      'merge',                   'Merge a school into another'),
    ('applications.read',               'applications', 'read',                    'Read instructor applications'),
    ('applications.edit',               'applications', 'edit',                    'Edit a pending application'),
    ('applications.approve',            'applications', 'approve',                 'Approve an application'),
    ('applications.reject',             'applications', 'reject',                  'Reject an application'),
    ('applications.read_files',         'applications', 'read_files',              'Open application files'),
    ('instructors.create',              'instructors',  'create',                  'Add an instructor'),
    ('instructors.read',                'instructors',  'read',                    'Read instructors'),
    ('instructors.suspend',             'instructors',  'suspend',                 'Suspend an instructor'),
    ('instructors.reinstate',           'instructors',  'reinstate',               'Reinstate an instructor'),
    ('instructors.change_placement',    'instructors',  'change_placement',        'Change an instructor school or branch'),
    ('staff_users.create',              'staff_users',  'create',                  'Create a content creator'),
    ('payments.read_all',               'payments',     'read_all',                'Read every payment'),
    ('payments.read_stuck',             'payments',     'read_stuck',              'Read stuck payments'),
    ('payments.resolve',                'payments',     'resolve',                 'Settle a stuck M-Pesa payment by hand'),
    ('instructors.read_own',            'instructors',  'read_own',                'Read your own instructor profile'),
    ('instructors.change_own_school',   'instructors',  'change_own_school',       'Change your own school'),
    ('instructors.change_own_branch',   'instructors',  'change_own_branch',       'Change your own branch'),
    ('referrals.create',                'referrals',    'create',                  'Refer a future instructor'),
    ('referrals.read_own',              'referrals',    'read_own',                'Read your own referrals'),
    ('referrals.read_all',              'referrals',    'read_all',                'Read every referral'),
    ('referrals.revoke',                'referrals',    'revoke',                  'Revoke an open referral'),
    ('lov.manage',                      'lov',          'manage',                  'Edit the lists of values'),
    ('purchases.create',                'purchases',    'create',                  'Buy a licence category'),
    ('purchases.read_own',              'purchases',    'read_own',                'Read your own purchases'),
    ('purchases.read_all',              'purchases',    'read_all',                'Read every purchase'),
    ('commissions.read_own',            'commissions',  'read_own',                'Read your own commissions'),
    ('payout_details.manage_own',       'payout_details', 'manage_own',            'Read and save your own payout details'),
    ('commissions.read_all',            'commissions',  'read_all',                'Read every commission'),
    ('payouts.read_all',                'payouts',      'read_all',                'Read payout batches and payout details'),
    ('payouts.manage',                  'payouts',      'manage',                  'Verify payout details, mark payouts, pause payouts'),
    ('purchases.refund',                'purchases',    'refund',                  'Refund a paid purchase'),
    ('invites.create',                  'invites',      'create',                  'Invite a student and cancel your own invites'),
    ('invites.read_own',                'invites',      'read_own',                'Read your own student invites'),
    ('invites.read_all',                'invites',      'read_all',                'Read every student invite')
ON CONFLICT (name) DO NOTHING;

-- admin holds every permission in the catalogue.
INSERT INTO public.tbl_role_permission (role_id, prm_id)
SELECT r.role_id, p.prm_id
FROM public.tbl_role r CROSS JOIN public.tbl_permission p
WHERE r.name = 'admin'
ON CONFLICT (role_id, prm_id) DO NOTHING;

-- content_creator holds the creator list.
INSERT INTO public.tbl_role_permission (role_id, prm_id)
SELECT r.role_id, p.prm_id
FROM public.tbl_role r
JOIN public.tbl_permission p ON p.name IN (
    'schools.create', 'schools.verify', 'schools.edit', 'schools.merge',
    'applications.read', 'applications.edit', 'applications.approve', 'applications.reject', 'applications.read_files',
    'instructors.create', 'instructors.read', 'instructors.suspend', 'instructors.reinstate', 'instructors.change_placement',
    'referrals.create', 'referrals.read_all', 'referrals.revoke',
    'commissions.read_own', 'payout_details.manage_own')
WHERE r.name = 'content_creator'
ON CONFLICT (role_id, prm_id) DO NOTHING;

-- instructor holds its own-profile permissions and the referral ones.
INSERT INTO public.tbl_role_permission (role_id, prm_id)
SELECT r.role_id, p.prm_id
FROM public.tbl_role r
JOIN public.tbl_permission p ON p.name IN (
    'instructors.read_own', 'instructors.change_own_school', 'instructors.change_own_branch',
    'referrals.create', 'referrals.read_own',
    'commissions.read_own', 'payout_details.manage_own',
    'invites.create', 'invites.read_own')
WHERE r.name = 'instructor'
ON CONFLICT (role_id, prm_id) DO NOTHING;

-- student holds the purchase permissions of its own.
INSERT INTO public.tbl_role_permission (role_id, prm_id)
SELECT r.role_id, p.prm_id
FROM public.tbl_role r
JOIN public.tbl_permission p ON p.name IN ('purchases.create', 'purchases.read_own')
WHERE r.name = 'student'
ON CONFLICT (role_id, prm_id) DO NOTHING;

-- Backfill: every existing user gets the role in tbl_user.role.
INSERT INTO public.tbl_user_role (usr_id, role_id)
SELECT u.usr_id, r.role_id
FROM public.tbl_user u
JOIN public.tbl_role r ON r.name = u.role
ON CONFLICT (usr_id, role_id) DO NOTHING;
