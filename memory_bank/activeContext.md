# Referral platform: active context (moved from the LMS memory bank 2026-12-17)

## 2026-12-17 INNOVATE: referral platform R1, proposing a school (separate repos, not LMS code)
Possibilities only, nothing decided. Duplicate handling: (a) exact normalised name+county returns the existing school (what the R1 backend agent is building now), (b) near matches prompt "is this your school?", (c) accept all and merge later; combinable. Unverified schools: usable at once vs badged everywhere with invites blocked until verified (spec already blocks invites for an unverified new school) vs excluded from DMS pitch counts until verified. Who proposes: inside the sign-up flow, after account creation only, or a public route with rate limit. Abuse limits: per-account daily cap, per-county cap, hold later proposals until the first is reviewed. Seeding: import a licensed-schools list as verified if obtainable. Merge: plain repoint vs keep old name as searchable alias; same-name branches auto-merge or staff decide. Proof of membership: school letter, instructor certificate, or school-contact approval (could double as first DMS link). Note: R1 code was already started by agents before this INNOVATE, so any option chosen may mean PLAN changes to it.

## 2026-12-17 PLAN: referral platform, shape fix + instructor onboarding + LMS permission model

Repos: BE d:\Coding\GoProjects\garipro-referral-backend, FE d:\Coding\ReactProject\garipro-referral-frontend (branch dev, nothing committed).

Decisions: content creators (and admin) add/verify/edit/merge schools (merges final, instructors move to target + email/SMS notice), onboard instructors (create account approved at once, or approve sign-ups; 4 files: ID front, ID back, licence, photo(image only); JPEG/PNG/PDF 5MB; kept forever; applications all kept, latest decision counts; reapply unlimited; rejection reason free text; email+SMS notices only, no login before approval). Duplicate = same national ID (encrypted) -> linked, approval only adds files. Licence number unique, encrypted, normalised (case/space), clash blocks sign-up. Creator edits pending applications only (reason, applicant told). Suspend/reinstate by creator/admin: reason+date+source (free text), loses login, old codes keep earning. Branch = optional free text, instructor may change own. School proposal only at onboarding or change of school; change takes effect at once, each change recorded. Admin keeps all rights; admin creates content creators. LMS permission model (tbl_role/permission/role_permission/user_role, per-request DB check, RequirePermission), minus role_action bundles, role-management API, branch gate; tbl_user.role + its CHECK stay. FE changes to match BE shapes. Defaults assumed: contact_taken block; rejected application's new school never created; branch routes unregistered not deleted; no rate limit on public apply; question/test role checks stay in services.
Open/out of scope: seeding (NTSA register not public), rate limiting, legal review, file retention, proof of school membership, invites/commission/payouts.

## Approved Checklist
A. Backend foundation
1. go.mod MinIO client + services/storage.go (put/presign/remove, swap hooks, from LMS without tenant).
2. db/common.go: encrypt p_instructor_licence_number, instructor_licence_number.
3. services/identity_normalise.go (national ID, licence number).
4. services/notice_service.go (hookable sender, notice texts).
5. tests/testutil DB helper (OpenDB, rolled-back Tx, RepoPath).
B. Permission model SQL (db/schema/rbac/)
6. 350 tbl_role, 351 tbl_permission, 352 tbl_role_permission, 353 tbl_user_role, 400 constraints.
7. 650 fnc_check_user_action, 651 fnc_get_user_session_state, 652 fnc_get_user_permissions, 653 spo_rbac_assign_role_to_user.
8. 850 seed_rbac (4 roles, permission catalogue, role-permissions, backfill tbl_user_role; idempotent).
C. Access layer
9. services/rbac_service.go (GetUserSessionState, GetUserPermissions).
10. utils/middleware.go: JWTWithRBACMiddleware (role+enabled from DB per request, 401 account_disabled), RequirePermission; keep JWTMiddleware/RequireRole.
11. GET /api/auth/permissions (controller + route).
12. Convert existing routes (mpesa admin -> payments.read_all/read_stuck, schools -> school permissions); routes.go uses new middleware.
D. Instructor domain SQL
13. school/353 tbl_school_edit.
14. instructor/360-365 tables (application, file, edit, profile, status event, placement change) + 410 constraints.
15. auth/654 spo_user_create_staff (also writes tbl_user_role).
16. instructor/670-69x procedures (submit, add file, list, get, edit, approve, reject, instructor list/get, suspend, reinstate, change school, set branch, fnc_get_my_instructor); create/approve write tbl_user_role.
17. school/663 spo_school_edit, 664 fnc_get_school_proposer, 665 fnc_list_school_instructor_contacts.
18. Replace school/662 spo_school_merge (repoint instructor profiles + pending applications).
19. Apply all SQL to garipro_referral in numeric order; rolled-back smoke script for every rule and the permission matrix.
E. Models/services/controllers/routes
20. models/instructor.go; services/instructor_errors.go.
21. services: application_service, instructor_service, staff_user_service; school edit+merge changes in school_service.
22. controllers: application, instructor, staff_user; school edit in school_controller.
23. routes/instructor_routes.go (permission gates), update school_routes.go, unregister branch routes (no deletes).
24. Go tests under tests/ (normalisers, validation, permission matrix via DB helper, notices via hook, mock storage); go build/vet/test.
F. Frontend
25. Fix types/school.ts + api/schoolService.ts to BE shapes; drop branch fns; add editSchool.
26. api/http.ts multipart; api/permissionService.ts; hasPermission in AuthContext.
27. types/instructor.ts, api/instructorService.ts, instructorErrors.ts.
28. Components: ApplyForm, ApplicationsQueue, ApplicationDetail, InstructorsList, InstructorDetail, CreateInstructorDialog, MyPlacement, StaffUsers; update SchoolPicker, AddSchoolDialog, AdminSchools.
29. Pages: /apply, /content-creator/{applications,instructors,schools}, /admin/{applications,instructors,users}, revised /instructor/school.
30. menuItems.ts (permission driven), siteConfig.ts (public /apply), login page link.
31. Node tests (school parsers, error classifiers, permission checks); tsc, lint, lint:css, test:api, build.
G. Joint check
32. Run BE+FE together, browser check (picker, apply, approve, reject, suspend -> next request refused, merge notice) with notices/storage mocked.
33. Update activeContext/progress and referral repo memory file; commit nothing unless asked.

## Standing instruction for EXECUTE (user, 2026-12-17): the code construct follows the LMS pattern end to end
Applies to every checklist item above, both repos. Only the tenant parts of the LMS do not apply (referral is public schema only).
- Layers: routes -> controllers -> services -> db. Controllers are thin package-level functions, services are package-level functions, no structs/receivers/DI, no New*() constructors. Pass *gin.Context straight through, never c.Request.Context().
- DB: stored procedures/functions only, never raw SQL from Go; db.OrderedParam with p_ names; no schema alias beyond public. SQL first, then model, service, controller, route.
- SQL naming: tbl_/spo_/fnc_, lowercase_underscores; files numbered 350 tables, 400 FK/constraints, 650+ functions, 850 seeds; IF NOT EXISTS / CREATE OR REPLACE; every table ends with date_created, last_updated (NOT NULL DEFAULT CURRENT_TIMESTAMP); GET functions return both; no destructive DDL without permission.
- Models only in models/ (requests, results, responses); snake_case json tags; every handler answers models.APIResponse{Success, Data, Error, Message}; errors wrapped with fmt.Errorf("context: %w"); typed service errors mapped in one respond*Error helper (SQLSTATE P0404/P0403/P0409/P0422 + code word, as the LMS does).
- Auth: JWT + RequirePermission("resource","action") per route; token generation in controllers only; services never import utils (use auth/).
- Tests under tests/<package>/ as external packages, shared helpers in tests/testutil; no tests beside code; never reach the real M-Pesa gateway, real SMS or email.
- Frontend follows amerxi/the existing referral frontend: pure service functions in src/api/ that never import each other, strict TypeScript no any, components as Name/index.tsx + CSS module with token variables, [ModuleName] console tags, existing ESLint/Stylelint rules.
- Any place where a referral need cannot follow the LMS pattern: stop and return to PLAN, do not improvise.

User clarification (2026-12-17): the referral system is SINGLE TENANT (GariPro itself). No tenants of any kind; schools are registry rows. Instruction files in both referral repos updated to say so. auth/caddy.go (tenant host routes) was copied as-is and stays unused; not removed.

### Checklist addition (user "yes", 2026-12-17)
H. 34. Remove the unused tenant-host Caddy client: delete auth/caddy.go and tests/auth/caddy_test.go; drop the word "Caddy" from the auth/ lines of the backend CLAUDE.md and .github/copilot-instructions.md; keep the CADDY_* keys in config/env.example.json and config/env.json (user asked for configs copied as is); then go build ./..., go vet ./..., go test ./tests/... Run it first among the backend items (before item 1) so later checks start clean.

## DONE 2026-12-17: referral instructor onboarding checklist items 1-34 (EXECUTE; review not yet run)
Items 1-12 (RBAC, storage, notices) by the backend agent, 13-24 (instructor SQL, services, routes, tests) by the instructor agent, 25-31 (frontend) by the frontend agent, 32 live check and 33 records by this session, 34 Caddy removal. Results and known gaps are in progress.md (2026-12-17). Both referral repos have uncommitted work on `dev`. Next: `/riper review` against the checklist above, then commits on request. Agent-noted contract choices: school_exists data.school_id, contact_taken data.field, no_change 422, "" branch_text clears, pending applications also block clashes, list order newest first.

## Approved Checklist (2026-12-17, user "approve the checklist") -- referral review follow-ups
Decisions: new permission `payments.resolve` (admin only) gates the M-Pesa resolve route; licence number stored UPPER CASE with spaces, hyphens and slashes removed (3-30 of A-Z0-9), national ID rule unchanged; Branches column removed from the schools table. Not included: Approve confirm step, sign-up rate limit, school seed. Review deviations 2-6 and 8 accepted by the user.
A. Resolve permission (backend)
1. db/schema/rbac/850-seed_rbac.sql: add payments.resolve, admin only, idempotent.
2. routes/mpesa_routes.go: POST /:paymentId/resolve -> RequirePermission("payments","resolve"); fix comment.
3. Update tests: tests/services/rbac_sql_test.go, rbac_service_test.go, tests/routes/school_routes_test.go (M-Pesa gates).
4. Apply 850 to garipro_referral; rolled-back check: admin has it, content creator and instructor do not.
B. Licence rule
5. services/identity_normalise.go: NormalizeLicenceNumber = upper case, strip spaces, hyphens, slashes; ValidLicenceNumber 3-30 A-Z0-9; ValidateLicenceNumber message; national ID untouched.
6. Update cases in tests/services/identity_normalise_test.go and instructor_validation_test.go.
7. tests/services/instructor_sql_test.go and instructor_service_integration_test.go: RTL-90211 and "rtl 90211/" clash; stored value reads RTL90211.
8. Frontend: licence validation and hint in src/utils/applicationForm.ts and src/components/instructors/ApplicationFields/index.tsx (+ node test if it covers licences).
9. Read-only: confirm db/schema/instructor/672 clash function and 410 unique indexes need no change.
C. Branches column
10. Frontend AdminSchools.tsx: remove the Branches column (branch_count stays optional in the type).
D. Contract document
11. docs/instructor_api.md: payments.resolve; school_exists data.school_id; contact_taken data.field; no_change 422; DB validation codes -> 422 validation_failed with data.fields; reinstate takes reason + source; pending applications also block clashes; placement branch_text absent keeps (clears on school change), "" clears; lists newest first; licence rule.
E. Checks
12. Backend go build, go vet, REQUIRE_DB=1 go test ./tests/... (report PASS/SKIP/FAIL).
13. Frontend tsc, lint, lint:css, test:api, build.
F. Notice assertions
14. Confirm the Go integration test asserts the reject and school-merge notices (contacts, reason/school names, no ID or licence number); add assertions if missing.
G. Live follow-up check
15. Run BE+FE (temp config copy with email/SMS off, local MinIO, throwaway OTP program): reject with reason; verify a school and apply to it via the picker; merge two schools (instructor moves, notice attempted in log); hyphenless licence -> 409 licence_taken; content creator 403 on resolve route, admin passes the gate (no real payment).
16. Clean up: delete test rows, restore the two staff contacts, remove the throwaway program, stop the servers I started.
H. Records
17. Update activeContext.md and progress.md. Commit nothing.

## Approved Checklist (2026-12-17, user "Approved") -- referral SchoolPicker: unmatched text becomes a proposal
Decisions: county stays required (backend unchanged); near-matches do not block; minimum 2 characters; exact-name (case-insensitive) match in results auto-selects that school; all four forms change together via the shared component.
1. SchoolPicker.tsx: one field; typed text (>=2 chars, nothing picked) sets newSchool.name automatically; County shown beneath; Town and School licence number under "More details"; keep debounced search and pick-list; exact-name auto-select; new hint text; drop "My school is not listed" / "Search for my school instead"; props unchanged.
2. SchoolPicker.module.css: styles for the proposal fields, existing theme variables only.
3. applicationForm.ts: reword the empty-school message ("Type your school's name and pick it, or add its county."); keep the other three forms' wording consistent.
4. EditApplicationDialog, MyPlacement, PlacementDialog: read-only check that validation matches; edit only if a mismatch appears.
5. Checks: tsc, lint, lint:css, test:api, build all clean.
6. Live browser check: unmatched name + county submits a proposal; picked match sends no proposal; exact existing name auto-selects.
7. Resume follow-up checklist items 15 (merge Alpha into Beta; Ann and application 135 move; notice in log), 16 (cleanup, restore users 2 and 3 contacts, stop servers), 17 (records).
8. Update activeContext.md and progress.md. Commit nothing.
No SQL, Go or API changes.
EXECUTE progress (SchoolPicker checklist, 2026-12-17): items 1-5 DONE (SchoolPicker.tsx + .module.css, applicationForm.ts message; EditApplicationDialog/MyPlacement/PlacementDialog checked, no edit needed). tsc clean; lint 0 errors / same 7 old warnings; lint:css 0 errors / same 6; test:api 24/24; build ok. Next: item 6 live browser check, then 7 (merge check, cleanup, restore users 2 and 3), 8 (records). Noted gap, not in checklist: referral frontend has NO breadcrumb component (amerxi has components/common/Breadcrumb); needs PLAN.
EXECUTE DONE (2026-12-17): SchoolPicker checklist items 1-8 and follow-up checklist items 15-17.
Live check: unmatched text -> proposal (app 136 stored name+county, 201); partial text lists matches + county box; picking a match drops the proposal; exact name auto-selects; 1 char shows the school error. Merge Alpha->Beta through the admin Schools page: 200, instructor profile moved to Beta, pending application repointed, approved/rejected keep the old id by design, notice attempted for email and SMS (skipped, channels off in temp config). Earlier: resolve gate, hyphenless licence clash, reject, approve all passed.
Cleanup: DB back to 3 users, 0 applications/schools/profiles; users 2 and 3 contacts restored; test OTPs after 14:00 removed; backend and Next servers stopped by PID; $TEMP scaffolding removed; no tmp_* dirs. Left: test objects in local MinIO bucket garipro-referral; nothing committed in either referral repo.
Open for PLAN (user asks, not built): steps (wizard) experience for onboarding; breadcrumbs (referral frontend has none, amerxi has components/common/Breadcrumb).

## Approved Checklist (2026-12-17, user "Approved") -- referral frontend: breadcrumb header on every page + onboarding steps wizard
Defaults: /login gets no breadcrumb; /apply gets the wizard header with trail "Sign in > Apply as an instructor"; first crumb "Home" -> ROLE_HOME[role]; steps: Your details, Where you teach, Documents, Review; review shows national ID in full; staff CreateInstructorDialog unchanged.
1. Add common/Breadcrumb (index.tsx + Breadcrumb.module.css) copied from amerxi; verify every var(--) exists in referral tokens, else nearest token and record.
2. PageShell renders Breadcrumb as the header: title, subtitle->description, actions->trailing, new optional trail prop; Home crumb from useAuth + ROLE_HOME; drop old heading styles; check mobile menu button.
3. Helper for the role's list page (e.g. staffListPath(role, 'applications')).
4. trail on ApplicationDetail (Applications), InstructorDetail (Instructors), TestRunner (Practice tests), QuestionForm (Questions); check the other 13 PageShell users.
5. Copy common/Wizard from amerxi (index.ts, Stepper.tsx/.css, WizardShell.tsx/.css, useLeaveGuard.tsx, useWizardSteps.ts); token check as item 1.
6. ApplicationFields optional section prop (details|school|documents); no prop = all sections (CreateInstructorDialog unchanged).
7. applicationForm.ts: step-to-fields map, validateStep(draft, step) reusing validateDraft, field-to-step lookup for server errors.
8. ApplicationReview component (+CSS): details, school (existing or "New school: name, county"), branch, file names, Edit links.
9. Rewrite ApplyForm to WizardShell + useWizardSteps; keep submit, error mapping, success screen; server error jumps to the step of the first bad field; Cancel -> /login; leave guard.
10. If test:api can load src/utils, test validateStep and field-to-step; else skip and record.
11. tsc, lint, lint:css, test:api, build all clean.
12. Live browser check at 1300 and 390 px: full wizard, server-error jump, leave dialog, Home crumb, detail parent crumb; temp config with email/SMS off; stop servers by PID.
13. Cleanup test rows and scaffolding, restore users 2 and 3, update activeContext.md and progress.md; commit nothing.
No backend/SQL/API changes.
PLAN INPUT (user, 2026-12-17, not yet planned): instructor sign-up should not be open to the public; an instructor comes in through a referral. Referrer = another instructor, or staff create the instructor directly. Open: link vs code, expiry/single use, school fixed or chosen, commission for instructor referrals. Needs /riper plan (backend + frontend).
PLAN INPUT (user): referred instructor gets a one-time link (not a typed code).
PLAN INPUT (user, settled): two ways in only. (1) An instructor self-onboards when they receive a one-time referral link (sent by an existing instructor or by staff); the link is checked against the referred person's email/phone and ID before the sign-up opens. (2) Staff create the instructor directly through the backend/staff screens (as today). No open public /apply. Also asked: ID type as an LOV (National ID, Passport, ...) and document file types as an LOV (LMS pattern). Also found: wizard header overflows on 390px (Next/Cancel off-screen).
EXECUTE DONE (2026-12-17): breadcrumb header + onboarding wizard checklist 1-13. Item 10 skipped (applicationForm.ts uses the @/ alias; node test harness cannot load it). Live check: wizard desktop all pass (validation per step, review, Edit keeps data, leave dialog, send 201, duplicate licence 409 jumps to details); signed-in headers pass (admin /admin/schools Home>Schools + Add school action; cc applications list and detail trail Home>Applications>Application from X; phone width header ok, menu button clear).
DEFECTS FOUND (not fixed, need PLAN): (1) wizard header 609px wide at 390px: Next/Cancel/Send off-screen and stepper clipped (copied amerxi WizardShell); (2) detail parent crumb "Applications" is a link to the same URL, so clicking it does not close the open detail (detail is list-page state); InstructorDetail has the same pattern. Also: user 2/3 otp_locked_until cleared during cleanup (was set by test logins).
Cleanup: DB 3 users, 0 applications/files/profiles/schools, users 2/3 emails restored, test OTPs removed, servers stopped by PID, $TEMP scaffolding and helper removed, no tmp_* dirs. MinIO test objects left in garipro-referral bucket. Nothing committed.
PLAN SCOPE (user, 2026-12-17): the next PLAN covers ALL of: (a) referral-only instructor sign-up: one-time link, sent by an existing instructor or staff, validated against the referred person's email/phone and ID; staff can still create instructors directly; no open public /apply; (b) ID type as an LOV (National ID, Passport, ...); (c) document file types as an LOV (LMS pattern); (d) DEFECT 1: wizard header off-screen Next/Cancel/Send and clipped stepper at 390px; (e) DEFECT 2: parent crumb on in-page detail (Applications / Instructors) does not close the open detail; (f) sign-up form has no side menu (already true in the app; mock updated).

## Approved Checklist (2026-12-17, user "Approved, no password login") -- referral-only instructor sign-up, ID-type + document-type LOVs, wizard phone fix, parent-crumb fix
EXPLICIT PERMISSIONS GIVEN: (1) drop CHECK chk_instructor_application_file_kind (validation moves into the procedure, reads the LOV); all other SQL additive. (2) add APP_BASE_URL to config/env.example.json ONLY (never read/edit config/env.json). DECISION: OTP-only login stays; no password login.
Defaults: links last 7 days, single use; max 20 open referrals per instructor; 5 wrong tries lock the link for good; apply token 30 min; link sent to the referred person by email+SMS (referrer never sees it); admin only edits the LOVs; seeds: identification_documents = National ID, Passport, Alien ID (pattern in lov_metadata), application_documents = id_front,id_back,licence,photo (label, mandatory, image_only, max_bytes, formats); match key for duplicates stays the number only (id_type_id stored); contact check accepts either contact the referrer entered; APP_BASE_URL default http://localhost:3611 in development else https://referral.garipro.com; no commission for instructor referrals (referrer recorded only); sign-up form has no side menu.
Contract
1. Extend docs/instructor_api.md: endpoints, permissions, error codes (referral_required, link_invalid, referral_mismatch, referral_locked, already_instructor, referral_limit), LOV endpoints.
Backend, LOVs
2. [DONE] Check how SQL files are loaded; register new files.
3. [DONE] db/schema/lov/: 366 tbl_core_lov_type, 367 tbl_core_lov, 411 constraints, 688 fnc_get_lovs_by_type_name, 689 spo_lov_create, 690 spo_lov_update, 851 seed (both types).
4. [DONE] db/schema/instructor/413: ADD COLUMN IF NOT EXISTS id_type_id on application and profile, backfill National ID; in 410 replace the file-kind CHECK with DROP CONSTRAINT IF EXISTS.
5. [DONE] Procedures 673, 675, 676 read document kinds and mandatory set from the LOV.
6. [DONE] models/lov.go, services/lov_service.go, controllers/lov_controller.go, routes/lov_routes.go; register in routes/routes.go. GET /api/lov/:type public; admin create/update behind lov.manage.
7. [DONE] services/identity_normalise.go ValidateIdentity(typeCode, value) from the type pattern; use in services/instructor_validation.go.
8. [DONE] services/storage.go and application validation read per-kind rules (image-only, size, formats) from the LOV.
Backend, referral
9. [DONE] db/schema/referral/: 368 tbl_instructor_referral, 412 constraints, 691 create (20-open cap, already-an-instructor check), 692 verify (match, attempts, lock, expiry), 693 list, 694 revoke.
10. [DONE] 675 takes optional p_referral_id and marks the referral used in the same transaction.
11. [DONE] rbac 850 seed: referrals.create (instructor, creator, admin), referrals.read_own (instructor), referrals.read_all + referrals.revoke (creator, admin), lov.manage (admin); idempotent.
12. [DONE] auth/referral_token.go: token generation, hash, apply token.
13. [DONE] models/referral.go, services/referral_service.go, services/referral_errors.go, controllers/referral_controller.go, routes/referral_routes.go; register.
14. [DONE] SendReferralNotice in services/notice_service.go; read APP_BASE_URL; key in config/env.example.json only.
15. [DONE] SubmitInstructorApplication requires the apply token; ID, type and verified contact fixed from the referral; 403 referral_required without; staff create unchanged.
Backend tests and checks
16. [DONE] Tests under tests/: referral procedures (create, cap, verify, attempts, lock, expiry, single use), LOV reads + lov.manage gate, submit gate and fixed fields, route permissions; update existing sign-up tests to use a token or the staff path.
17. [DONE] go build, go vet, REQUIRE_DB=1 go test ./tests/... with 0 skips, 0 failures.
Frontend
18. [DONE] src/types/lov.ts, src/types/referral.ts, src/api/lovService.ts, referralService.ts, referralErrors.ts; node tests for the error classifier.
19. [DONE] ApplicationFields and CreateInstructorDialog use ID type select and document upload fields from the LOVs; review step matches.
20. [DONE] Wizard step "Confirm it's you", closed /apply page, apply-token handling; ID, type and contact read-only after verification.
21. [DONE] Referral pages /instructor/referrals, /admin/referrals, /content-creator/referrals, create-referral dialog, "Referrals" menu items (PERMISSION_MENU); change login page link text.
22. [DONE] Defect 1: WizardShell.module.css and Stepper.module.css stack under 640px (circles only plus current label; Back/Cancel/Next on their own row; no large right padding).
23. [DONE] Defect 2: Breadcrumb item optional onClick; wire in ApplicationDetail and InstructorDetail via the existing back handler.
24. [DONE] tsc, lint, lint:css, test:api, build all clean.
Live check and cleanup
25. Live check on temp config with email/SMS off: create referral as instructor and as staff; verify wrong ID and right one; lock after five wrong tries; submit via link; reuse fails; /apply without link; staff-create an instructor; phone layout at 390 and 360; parent crumb closes detail.
26. Cleanup test rows, scaffolding, servers by PID; restore users 2 and 3; update activeContext.md and progress.md; commit nothing.
Execution note: write item 1 first, then a backend agent and a frontend agent in parallel against that contract (code writers on sonnet).

## PLAN INPUT (2026-12-17, recorded during EXECUTE; not yet planned or approved)
Two additions the user asked to put in the next plan. Do not implement until `/riper plan` and approval.
1. Referral link token generated in PL/pgSQL (pgcrypto gen_random_bytes) inside spo_referral_create, store only a hash, return the plain token once to Go for the notice. Open point: the HMAC key (JWT_SECRET_KEY) lives in Go, so use a DB-side pepper or plain SHA-256 of the 256-bit token. Apply token stays in Go. Currently in Go: auth/referral_token.go, 691, 692. Revisit after the backend agent reports.
2. Counties as a list of values (type `counties`), seeded with the 47 LMS counties (codes 001-047, names from lms db/seed/public/870-seed_ntsa_lovs.sql, metadata {display_name, sort_order}), edited with lov.manage. School and application county stored as the county code and validated as an enabled county (LMS error `invalid_county`). Touches: school and application SQL, school picker and proposed-school form, validation, docs/instructor_api.md, mockup.
Verify rule confirmed by user: self-onboarding matches email+ID or phone+ID.

## PLAN DRAFT (2026-12-17, awaiting approval) - follow-ups to referral sign-up
User said "remove old procedures" (answers the old-submit question): drop the old 14-argument spo_instructor_application_submit. Same logic covers the old overloads of spo_referral_create (p_token_hash) and fnc_referral_verify (hash argument) that a signature change would leave behind. Destructive DDL scope is ONLY: DROP PROCEDURE/FUNCTION IF EXISTS on those three old signatures. Still open: county stored as code (recommended) - not yet answered; checklist not yet approved.
Checklist as drafted in chat: 1 contract doc; 2 counties seed (47, LMS codes 001-047); 3-4 token made in SQL (gen_random_bytes, SHA-256, OUT p_token; verify takes plain token); 5 county validation in 654/663/675 (invalid_county 22023); 6 county_name in JSON fns; 7 limit=0 means no limit; 8 Go cleanup (drop token funcs, redact p_token, errors); 9 tests; 10 apply SQL + build/vet/test; 11 frontend county selects; 12 referral contacts read-only; 13 frontend checks; 14 mockup; 15 live check; 16 cleanup. New item 5b: DROP the three old signatures after the new ones are applied.

## Approved Checklist (2026-12-17, user "Approved, store the county code") - referral follow-ups
Permissions: additive SQL, plus ONLY these drops: DROP PROCEDURE/FUNCTION IF EXISTS on the old 14-arg spo_instructor_application_submit, the old spo_referral_create (p_token_hash) and the old fnc_referral_verify (hash arg). County stored as the code (001-047).
Backend (sonnet agent): 
1 [DONE] docs/instructor_api.md: counties type, county_name, invalid_county, plain-token notes (token never in a response).
2 [DONE] lov/851: counties type + 47 values (codes 001-047, names from lms db/seed/public/870-seed_ntsa_lovs.sql), idempotent.
3 [DONE] referral/691: generate token in SQL (gen_random_bytes(32), base64url 43 chars), store SHA-256 hex, OUT p_token; remove p_token_hash.
4 [DONE] referral/692: take plain p_token, hash in SQL.
5 [DONE] school/654, 663, instructor/675: validate county code against enabled counties list; raise invalid_county 22023.
5b [DONE] After new versions apply, DROP the three old signatures (above); 675 drops the staff-only wrapper.
6 [DONE] county_name in fnc_school_json, school search (filter by code), 670, 671.
7 [DONE] fnc_list_* and Go list callers: limit 0 = no limit.
8 [DONE] Go: remove GenerateReferralToken/HashReferralToken(WithSecret); update referral_service.go; redact p_token in db/helpers.go; add invalid_county to school_errors.go and instructor_errors.go; drop county_too_long checks.
9 [DONE] Tests: SQL token tests, county tests (valid, disabled, unknown, renamed keeps working), update school/application tests to codes.
10 [DONE] Apply SQL to dev DB in order; go build, go vet, REQUIRE_DB=1 go test ./tests/... 0 skips 0 fails; gofmt only the 2 old files.
Frontend (sonnet agent):
11 [DONE] County becomes a select from the counties LOV (name shown, code sent) in SchoolPicker, AddSchoolDialog, EditSchoolDialog, AdminSchools, ApplicationFields, ApplicationReview, ApplicationDetail, EditApplicationDialog, PlacementDialog, MyPlacement; update types, applicationForm.ts, schoolErrors; remove county length checks.
12 [DONE] Referral contacts read-only for every contact the referral carries; applicant fills only the missing one.
13 [DONE] tsc, lint (0 errors), lint:css, test:api, build clean.
Me:
14 Update mockup (county select, confirmed contacts read-only).
15 Live check on temp config, email/SMS off: referral as instructor and staff, wrong/right ID, lock after 5, submit and reuse link fails, /apply without link, staff-create, phone layout 390/360, parent crumb, county select and bad county refused.
16 Cleanup rows, scaffolding, servers by PID; restore users 2 and 3; update activeContext/progress; commit nothing.

## INSTRUCTION CHANGE (2026-12-17, user): Playwright/live browser checks move to REVIEW and run only when called for.
Item 15 of the referral follow-ups checklist (live check) is therefore NOT run in EXECUTE; it becomes the REVIEW live-check list, run only when the user asks. Item 16 cleanup applies only if a live run happened (plus the final records update). Saved as memory feedback_playwright_in_review.md.

## REVIEW ACCEPTED (2026-12-17, user "Accept the review")
Referral follow-ups checklist (items 1-14, 5b) accepted with the 8 listed deviations. Checklist cleared: nothing in-flight. Item 15 (live Playwright check) not run; runs only in REVIEW when the user asks. Nothing committed in either referral repo. Next work (not planned): school seed (on hold), prod MinIO bucket, commission ledger and payouts, proof of school membership, spec legal/accountant/B2C/refund items.

## PLAN DRAFT 2026-12-17 (user /riper plan): two frontend defects from the live check
Repo: garipro-referral-frontend only. (A) ReferralsList asks for "my referrals" before permissions load, so a content creator gets 403s. Cause: AuthContext has no "permissions loaded" flag; permissions is [] until getMyPermissions returns. Plan: add `permissionsReady` to AuthContext (true once the list for the current user has loaded or failed), and ReferralsList makes no request until it is true. (B) Stepper has no aria-current="step": add it to the active step's row/column element. Static checks only (tsc, lint, lint:css, test:api, build); live recheck is REVIEW on request. Awaiting approval; no checklist recorded yet.

## Approved Checklist (2026-12-17, user "ok") - referral frontend defects
1. AuthContext.tsx: add `permissionsReady: boolean` to the context type.
2. AuthContext.tsx: on a failed permission load, record an empty list for the user so the flag turns true.
3. AuthContext.tsx: `permissionsReady` = signed in and the loaded list belongs to that user; add to the memoised value and deps.
4. ReferralsList/index.tsx: read `permissionsReady` from useAuth.
5. ReferralsList/index.tsx: list fetch returns an empty page without a request while not ready; add it to the deps.
6. ReferralsList/index.tsx: table counts as loading while not ready.
7. Wizard/Stepper.tsx: `aria-current="step"` on the active step's row/column element only.
8. Run tsc --noEmit, eslint, lint:css, npm run test:api, npm run build in the frontend; fix only what these changes caused.
9. Update progress.md and activeContext.md; no commit, no live check unless asked.
Status: approved, waiting for `/riper execute`.
Status 2026-12-17: checklist items 1-9 done; pending REVIEW on user command.
REVIEW ACCEPTED 2026-12-17 (user): referral frontend defects checklist cleared. Uncommitted in garipro-referral-frontend (3 files). No task in flight.

## PLAN DRAFT 2026-12-17 (user /riper plan): rate limit on POST /api/referrals/verify
Findings: the link token is 256 bits, so guessing is not the risk; the risks are request floods on a public endpoint (the DB write path takes a row lock) and a person holding the link being able to lock it (intrinsic, not solved by an IP limit). gin's default trusts every proxy, so ClientIP() follows X-Forwarded-For and a per-IP limit is spoofable until trusted proxies are set; main.go sets none today and nothing uses ClientIP yet. Proposed: in-memory per-IP limiter as a utils middleware factory (closure state, no struct), 20 requests per 60 s per client IP, 429 `rate_limited` + Retry-After + data.retry_after_seconds, runs before the handler so it never counts as a wrong try; env key TRUSTED_PROXIES (comma list, empty = trust none) in env.example only; frontend maps rate_limited; docs updated. Alternative kept: DB-backed counter (OTP precedent; survives restarts and several instances; adds a write per request). Awaiting approval; no checklist recorded yet.

## Approved Checklist (2026-12-17, user "Approved, production sits behind Caddy") - rate limit on verify
Decisions: in-memory per-IP limiter, 20 requests per 60 s, 429 rate_limited + Retry-After + data.retry_after_seconds; TRUSTED_PROXIES (comma list, empty = trust none) in config/env.example.json only (development empty; production example 127.0.0.1 = Caddy on the same host, to be confirmed by the user before deploy; config/env.json is never edited by me).
1. Backend config/env.example.json: add TRUSTED_PROXIES in both blocks.
2. Backend cmd/server/main.go or routes/routes.go (wherever the router is built): read TRUSTED_PROXIES and call SetTrustedProxies; empty = none.
3. New utils/rate_limit.go: RateLimit(name, max, window) factory, per client IP, 429 in the APIResponse envelope with Retry-After, sweep and entry cap.
4. routes/referral_routes.go: limiter on POST /referrals/verify (20 per 60 s); update the route comment.
5. New tests/utils/rate_limit_test.go: N pass, N+1 gets 429 with Retry-After and retry_after_seconds, IPs counted apart, window reopens, idle entries swept.
6. tests/routes/ test: a throttled verify never reaches the controller, so no wrong try is counted.
7. Backend docs/instructor_api.md: 429 rate_limited and TRUSTED_PROXIES.
8. Frontend src/api/referralErrors.ts: rate_limited wording and a wait-seconds reader; extend referralErrors.node.test.mjs.
9. Frontend ApplyForm/index.tsx: on rate_limited show the wait message on Confirm, tries-left unchanged.
10. Static checks: backend build, vet, REQUIRE_DB=1 go test ./tests/... -count=1; frontend tsc, npm run lint, lint:css, test:api, npm run build. No browser check.
11. Update referral memory_bank progress.md and activeContext.md; no commit.
Status: approved, waiting for `/riper execute`.
Status 2026-12-17: rate-limit checklist 1-11 done; pending REVIEW on user command.
REVIEW ACCEPTED 2026-12-17 (user): rate-limit checklist cleared. Uncommitted in backend (7 files + memory bank) and frontend (3 files).

## PLAN 2026-12-17: ::1 in the production TRUSTED_PROXIES example
Finding (live check): a proxy connecting over IPv6 loopback (::1) is not covered by 127.0.0.1, so its X-Forwarded-For is ignored and all visitors share one allowance. Code is correct; only the example value and the docs need the address. Config file name, parse code and tests stay as they are (the existing parse accepts a comma list; ::1 is a valid entry).
Open question: which address Caddy really connects from on the server (loopback v4, v6, or another host). Plan uses "127.0.0.1,::1" as the example; the server's own config/env.json is set by the user.
1. config/env.example.json: production TRUSTED_PROXIES from "127.0.0.1" to "127.0.0.1,::1".
2. docs/instructor_api.md rate-limit paragraph: production example becomes `127.0.0.1,::1`; add one sentence that a proxy reaching the server over IPv6 loopback needs ::1 listed, and that the listed address must be the one the proxy connects from.
3. No Go, test, frontend or config/env.json change. Checks: node JSON parse of env.example.json (no output of values beyond ok), go build and go vet unchanged, no test run needed beyond REQUIRE_DB=1 go test ./tests/... -count=1.
4. Update memory_bank progress.md and activeContext.md; no commit.
Status: awaiting approval.
Status 2026-12-17: ::1 checklist 1-4 done; pending REVIEW on user command.
REVIEW ACCEPTED 2026-12-17 (user): ::1 checklist cleared. Uncommitted: env.example.json, docs/instructor_api.md, memory bank.

## PLAN 2026-12-17: R2 student purchases (first), then R4 ledger and payouts as a second plan
User decisions: R2 first then R4; batch pays itself with a pause switch (no approval step); payout-details table with verified flag (for R4); no B2C yet.
Facts: no student sign-up, licence category, purchase or rate objects exist; tbl_mpesa_payment already has purchase_id (no FK) + purpose and services.SetPaymentFulfilmentHook; InitiateMpesaPayment takes a request and charges synchronously; reconciler repairs undelivered payments; spec R2: KES 1,000 per category incl. VAT, access only after the M-Pesa confirmation, one purchase per student per category, tbl_purchase pending/paid/failed/refunded with net_amount and vat_amount fixed at payment time (VAT 16% as a setting with a start date), invite optional (R3 later).
Draft checklist (R2 core, no invites, no installments, no content access yet; awaiting approval):
1. db/schema/lov: seed LOV type licence_categories (A, A_TAXI, B1, B2, C) in 851-seed_lov.sql additive.
2. db/schema/public/billing: 350-tbl_rate.sql (rate_key, amount, effective_from; keys student_price, vat_rate), 351-tbl_purchase.sql (student user id, category code, amount, net_amount, vat_amount, status, paid_at, mpesa payment id, unique per student+category while pending/paid), 400-fk_purchase.sql (FK to tbl_user, mpesa payment), 650 fnc_get_rate, 651 spo_purchase_start (checks category LOV, no existing pending/paid, reads rates, returns purchase id), 652 spo_purchase_mark_paid (idempotent, splits net/VAT from the rate, sets paid_at), 653 spo_purchase_mark_failed, 654 fnc_get_my_purchases, 655 fnc_get_purchases (staff list), 850-seed_rate.sql (price 1000, VAT 16).
3. db/schema/rbac: add permissions purchases.create, purchases.read_own, purchases.read_all; student gets create and read_own, admin all (additive seed).
4. models/purchase.go: StartPurchaseRequest, Purchase, filters. services/purchase_service.go: StartPurchase (spo_purchase_start then InitiateMpesaPayment with purpose course_category and the purchase id), the fulfilment hook registered from main (marks paid or failed), GetMyPurchases, GetPurchases. Errors in services/purchase_errors.go (category_invalid, already_purchased).
5. controllers/purchase_controller.go and routes/purchase_routes.go: POST /api/purchases, GET /api/purchases/mine, GET /api/purchases (staff); register in routes.go; hook in cmd/server/main.go.
6. Student sign-up: separate decision (OTP login needs an existing user). Proposed: POST /api/students/register (public, rate limited like verify) creating a student user from name, email and phone, then OTP login as today.
7. Tests under tests/: db (purchase_mark_paid idempotent, VAT split 862.07/137.93, duplicate refused), services (hook marks paid, failure path), routes (permissions). No real gateway: SetMpesaGatewayForTest.
8. docs/purchases_api.md and env.example (no new keys); update memory bank. Frontend (student catalogue and pay page) is a separate plan.
Open questions for the user: student sign-up (item 6) in this plan or separate; refunds in R2 or with R4.
Status: awaiting approval; nothing executed.

## Completed Checklist (R2 student purchases) 2026-12-17 - review accepted, cleared
Approved by the user with: student sign-up IS in this plan (item 6); refunds are NOT in R2 (they come with R4, where they reverse commissions). Items 1-8 as drafted in the PLAN above (LOV categories; billing tables rate + purchase with net/VAT split, procedures and functions; purchases.* permissions; models, service, errors and the fulfilment hook registered in main; purchase routes; POST /api/students/register public and rate limited; tests under tests/ with the test gateway only; docs and memory bank). Not in scope: R2b installments, R3 invites, content access, frontend, refunds, R4 ledger.
Status: items 1-8 DONE; REVIEW ACCEPTED 2026-12-17; checklist cleared.
Item 7 DONE: tests/services/purchase_sql_test.go (5), tests/services/purchase_service_test.go (6 incl. 2 subtests), tests/routes/purchase_routes_test.go (3); tests/services/rbac_sql_test.go now expects the student role to hold purchases.create and purchases.read_own. Item 8 DONE: docs/purchases_api.md, progress.md.
Deviation approved 2026-12-17 (user): licence category LOV codes are lowercase a, a_taxi, b1, b2, c (tbl_core_lov chk_core_lov_code allows [a-z0-9_] only); labels stay Class A etc.; API category_code is lowercase. Existing constraint unchanged.

## Completed Checklist (externalize rate limit and OTP constants) 2026-12-17 - review accepted, cleared
Approved by the user. Keys (default): RATE_LIMIT_STUDENT_REGISTER_MAX 20, RATE_LIMIT_STUDENT_REGISTER_WINDOW_SECONDS 60, RATE_LIMIT_REFERRAL_VERIFY_MAX 20, RATE_LIMIT_REFERRAL_VERIFY_WINDOW_SECONDS 60, OTP_TTL_SECONDS 300, OTP_MAX_ATTEMPTS 5, OTP_LOCK_SECONDS 900, OTP_MAX_SENDS_PER_HOUR 5, APPLY_TOKEN_TTL_SECONDS 1800. Read at use time (not package init); missing/invalid/<=0 falls back to the default; new keys in env.example.json only. OTP code length stays 6; referral link TTL and attempts stay in SQL.
1. config/env_value.go EnvInt. 2. auth/settings.go five functions; remove the constants (keep OTPCodeLength, ReferralLinkTTL, ReferralMaxAttempts). 3. Update users of the constants (auth/otp.go, email.go, sms.go, referral_token.go, services/auth_service.go, referral_service.go). 4. Routes read the four rate-limit values via config.EnvInt. 5. env.example.json nine keys, both blocks. 6. Tests (tests/auth updates, tests/config, settings defaults and overrides, route 429 threshold). 7. Docs instructor_api.md and purchases_api.md. 8. build, vet, gofmt, REQUIRE_DB=1 go test (baseline 149 in 7 packages); update progress.md and activeContext.md.
Status: items 1-8 DONE; REVIEW ACCEPTED 2026-12-17; checklist cleared. Extra, user-requested: config standard added to CLAUDE.md and copilot-instructions.md.

## Completed Checklist (R2 frontend student pages) 2026-12-17 - review accepted, cleared
Approved by the user. Frontend repo d:\Coding\ReactProject\garipro-referral-frontend; no backend change; static checks only (live browser check is REVIEW, on request); no commit until asked. Price shown from NEXT_PUBLIC_STUDENT_PRICE_KES (server always charges its own amount). /student/payments left as is.
1. types/purchase.ts. 2. api/purchaseService.ts (+ licence_categories in LovTypeName and getLicenceCategories). 3. api/purchaseErrors.ts. 4. api/__tests__ purchaseErrors and purchaseService node tests. 5. siteConfig price setting + .env.local.example, /register public path and no menu, login link. 6. /register page + StudentRegisterForm. 7. /student/courses page + CategoryCards, BuyDialog, MyPurchases; student menu and dashboard tile. 8. /admin/purchases + PurchasesTable with filters/paging; permission menu purchases.read_all. 9. tsc, lint, lint:css, test:api, build. 10. memory bank (+ docs note only if a matching page exists).
Status: items 1-10 DONE; REVIEW ACCEPTED 2026-12-17; checklist cleared.

## Approved Checklist (2026-12-17, user "Approved, start with /riper execute") -- guarded test sign-in code OTP_TEST_CODE
Decisions: key OTP_TEST_CODE (default empty = off) honoured only when GO_ENV is development and the value is exactly six digits; then no email/SMS is sent and only the user id is logged; hash, expiry, lock and hourly send limit unchanged; startup warning when set but ignored; config/env.json is never edited (user adds the key); example file only. R4 plan is separate and still pending (spec extracted; open: weekly cap amount, purchase-to-instructor link).
1. auth/settings.go OTPTestCode(). 2. auth/otp.go comment. 3. services/auth_service.go SendOTP uses it and skips sending. 4. cmd/server/main.go startup warning. 5. config/env.example.json key in both blocks. 6. Tests (tests/auth, tests/services). 7. CLAUDE.md, .github/copilot-instructions.md, docs note. 8. go build, vet, gofmt touched files, REQUIRE_DB=1 go test ./tests/... (baseline 161 in 8 packages). 9. Update progress.md and activeContext.md; no commit.

## Completed Checklist (guarded test sign-in code OTP_TEST_CODE) 2026-12-17 - review accepted, cleared
Items 1-9 done; deviations accepted. Nothing in flight. Next: R4 commission ledger and payouts plan on user command.

## PLAN DRAFT 2026-12-18 (user /riper plan): R4 commission ledger and payouts, backend only
User answers: purchase gets nullable referrer (instructor) and creator columns, set later by R3/R3b; creator rows written only when a creator is set; weekly cap default KES 500,000 (env key); refund after batched/paid = negative row netted off the next payout. Frontend is a separate plan. No checklist recorded until approved; full draft is in the chat reply.

## Approved Checklist (2026-12-18, user "Approved, start with /riper execute") -- R4 commission ledger and payouts (backend only)
Decisions: purchase gets nullable referrer_usr_id and creator_usr_id (set later by R3/R3b); creator rows only when creator set; commission, WHT, hold days as dated rows in tbl_rate (not new rate tables); WHT gross = net/(1 - rate/100); earner gets net, GariPro pays WHT on top; statuses held/payable/batched/paid/reversed, batch open/paused/closed, payout pending/sending/paid/failed; append-only triggers; payout gate = verified number + KRA PIN + no spike (>20 sales/day) + no 72h number hold + total >= min; cap exceeded => batch paused, alert; pause switch in tbl_setting; late refund = negative row netted off next payout; B2C is R5 (admin marks payouts paid by hand). Env keys (example.json only): PAYOUT_MIN_KES 1000, PAYOUT_WEEKLY_CAP_KES 500000, PAYOUT_SPIKE_SALES_PER_DAY 20, PAYOUT_NUMBER_CHANGE_HOLD_HOURS 72, PAYOUT_BATCH_HOUR 6, COMMISSION_JOB_INTERVAL_SECONDS 3600. Permissions: commissions.read_own + payout_details.manage_own (instructor, content_creator); commissions.read_all, payouts.read_all, payouts.manage, purchases.refund (admin). Permission count 29 -> 35.
A. 1 docs/commission_api.md (contract, written first). 2 billing/352 + 401 purchase columns. 3 public/commission/350-354 tables + 400 constraints + 410 triggers. 4 850 seed rates/setting. 5 650+ procedures and functions (each write calls spo_audit_log_write). 6 replace spo_purchase_mark_paid (same signature) to write commissions. 7 rbac 850 six permissions. 8 db/common.go encrypted names (mpesa_phone, kra_pin, previous_mpesa_phone).
B. 9 models/commission.go, payout.go. 10 services commission_service, payout_service, commission_errors. 11 commission_jobs.go (sweep, Friday batch, hookable alert sender, number-change notice). 12 controllers + routes/commission_routes.go + refund route + routes.go. 13 main.go starts jobs; env.example.json six keys.
C. 14 SQL tests (rolled back). 15 service and route tests, no real sends. 16 RBAC test counts 29 -> 35.
D. 17 apply SQL in order (no destructive DDL), go build, go vet, REQUIRE_DB=1 go test ./tests/... (baseline 174). 18 progress.md, activeContext.md; commit nothing.

## EXECUTED 2026-12-18: R4 commission ledger and payouts checklist items 1-18 (backend), uncommitted
All items done; 206 tests pass. Next: /riper review on user command. Then the user decides on commit, push, and the R4 frontend plan. User still adds OTP_TEST_CODE to their own config/env.json.

## Completed Checklist (R4 commission ledger and payouts, backend) 2026-12-18 - review accepted, not committed
Checklist items 1-18 done; 206 tests pass. Nothing in flight. Next on user command: commit/push, R4 frontend plan, R3 invites, R3b, R5 B2C.

## PLAN DRAFT 2026-12-18 (user /riper plan): R4 frontend pages
Earner page "Earnings" (/instructor/earnings, /content-creator/earnings: payout details panel, totals, commissions table); admin /admin/commissions, /admin/payout-details (verify), /admin/payouts (batches, pause switch) and /admin/payouts/[id] (mark paid/failed, WHT schedule CSV); refund button on AdminPurchases. No checklist recorded until approved; full draft is in the chat reply.

## Approved Checklist (2026-12-18, user "Approved, start with /riper execute") -- R4 frontend pages (garipro-referral-frontend only)
Decisions: one Earnings page per earner role (payout details panel + totals + commissions table); CSV of the WHT schedule built in the browser; refund button on paid rows of /admin/purchases. Area guard already follows roleForPath, so no guard change is needed.
1 src/types/commission.ts, payout.ts. 2 src/api/commissionService.ts (getMyCommissions, getCommissions, refundPurchase). 3 src/api/payoutService.ts (11 functions, writes never retried). 4 src/api/commissionErrors.ts. 5 src/utils/whtCsv.ts. 6 node tests (services, classifier, CSV). 7 components/earnings/PayoutDetailsPanel + Earnings + pages instructor/earnings, content-creator/earnings. 8 payouts/CommissionsAdmin + admin/commissions. 9 payouts/PayoutDetailsAdmin + admin/payout-details. 10 payouts/BatchesList (pause switch with confirm) + admin/payouts. 11 payouts/BatchDetail (mark paid/failed dialogs, WHT schedule, CSV) + admin/payouts/[id]. 12 PurchasesTable row-actions prop + purchases/RefundDialog, used by AdminPurchases for paid rows. 13 menuItems.ts permission entries (Earnings commissions.read_own; Commissions commissions.read_all; Payouts and Payout details payouts.read_all). 14 tsc, lint, next build (webpack), node tests; no live check; update progress.md and activeContext.md; commit nothing.

## EXECUTED 2026-12-18: R4 frontend checklist items 1-14 (frontend repo, uncommitted)
tsc, node tests (62), next build pass. Next: /riper review on user command; a live check of the admin pages needs an admin sign-in.

## Completed Checklist (R4 frontend pages) 2026-12-18 - review accepted, not committed
Items 1-14 done; tsc, 62 node tests, next build pass. Nothing in flight. Next on user command: commit/push the frontend, live check, R3, R3b, R5.

## PLAN DRAFT 2026-12-18 (user /riper plan): R3 student invites, backend only
Spec (sections 01, 10, 28, 29): one-time 10-char code sent by SMS with a link, hash stored, 7 days, one live invite per phone+category, first conversion owns the category, self-invite refused, cancel frees the phone, daily invite limit (value not given). Draft: attribute a purchase by matching the student's account phone and category to an active invite (no code needed at purchase); public verify endpoint prefills the sign-up page; invites for instructors only (creators come with R3b). No checklist recorded until approved; full draft is in the chat reply.

## Approved Checklist (2026-12-18, user "Approved, start with /riper execute") -- R3 student invites (backend only)
Decisions: tbl_student_invite (code hash only, student phone encrypted, status active/used/cancelled, expired derived from expires_at); attribution at purchase start by matching the signed-in student's account phone + category to an active invite (no code at purchase), stamping purchase.referrer_usr_id, invite_id, school_id; mark_paid marks the invite used; failed payment leaves it active; public verify endpoint (rate limited) returns first name + category only; instructors only (creators in R3b); no licence-expiry check (no column); list shows name + masked phone. Defaults: INVITE_DAILY_MAX 30, INVITE_EXPIRY_DAYS 7, RATE_LIMIT_INVITE_VERIFY_MAX 20 / _WINDOW_SECONDS 60. Permissions invites.create + invites.read_own (instructor), invites.read_all (admin): 35 -> 38.
1 docs/invite_api.md. 2 db/schema/public/invite/350 table + 400 constraints, billing/353 alter purchase (invite_id, school_id) + 402 FK. 3 rbac 850 three permissions. 4 procedures/functions from 650 in invite folder (spo_invite_create, spo_invite_cancel, fnc_invite_verify, fnc_get_my_invites, fnc_get_invites; each write calls spo_audit_log_write, ids only). 5 replace spo_purchase_start and spo_purchase_mark_paid (same signatures). 6 auth/invite.go (GenerateInviteCode, HashInviteCode, ValidInviteCodeFormat); db/common.go student_phone/p_student_phone. 7 models/invite.go, services/invite_service.go, invite_errors.go (SMS on create, failure never fails creation, link returned once). 8 controllers/invite_controller.go, routes/invite_routes.go, routes.go. 9 env keys in env.example.json only. 10 tests (SQL rolled back incl. conversion writes R4 commission; service/route no real SMS; RBAC 38; env keys; encryption). 11 apply SQL in order, go build, go vet, REQUIRE_DB=1 go test ./tests/... (baseline 206), memory bank, commit nothing.

## PLAN INPUT (2026-12-18, recorded during R3 EXECUTE; not yet planned or approved)
User: "Can we change we have the payout period configurable" (R4 payouts run weekly on Friday today; the day, hour and period would become settings). Needs /riper plan after R3.

## EXECUTED 2026-12-18: R3 student invites checklist items 1-11 (backend, uncommitted)
249 tests pass. Next: /riper review on user command; then the payout period plan (PLAN INPUT above), R3 frontend, R3b, R5.

## REVIEW 2026-12-18: R3 student invites (backend). Verdict: matches plan with 4 noted deviations (unknown list status 422, school must be status verified, agent choices where contract silent, admin passes gates via seed). Build, vet clean; 249 tests pass. Awaiting accept.

## Completed Checklist (R3 student invites, backend) 2026-12-18 - review accepted, not committed
Items 1-11 done; 4 deviations accepted; 249 tests pass. Nothing in flight. Next on user command: commit/push, payout period plan, R3 frontend, R3b, R5.

## PLAN DRAFT 2026-12-18 (user /riper plan): R3 invites frontend
Frontend repo only. Replace the /instructor/invites placeholder with a list (status tabs, cancel) and an Invite a student dialog (link shown once with copy and WhatsApp); admin /admin/invites list (invites.read_all); /register?invite=code verifies the code and shows a banner with first name and category; types, invite service, errors classifier, node tests, menu entry. No checklist recorded until approved; full draft is in the chat reply.

## Approved Checklist (2026-12-18, user "Approved, start with /riper execute") -- R3 invites frontend (garipro-referral-frontend only)
Decisions: instructor /instructor/invites (status tabs, cancel with confirm, Invite a student dialog; link shown once with Copy and WhatsApp), admin read-only /admin/invites (invites.read_all, instructor column), /register?invite=code verifies once and shows banner + first name prefill + same-phone hint (failure = one generic notice, form still works). Next enabled only on a full page of 25 (count = rows returned). Admin menu via PERMISSION_MENU. Static checks only; no commit.
1 src/types/invite.ts. 2 src/api/inviteService.ts (createInvite, listMyInvites, cancelInvite, listInvites, verifyInvite; writes never retried, verify public, once). 3 src/api/inviteErrors.ts. 4 node tests inviteErrors + inviteService. 5 components/invites/CreateInviteDialog (+CSS). 6 components/invites/InvitesList (+CSS), one component both roles. 7 pages instructor/invites (replace placeholder) and admin/invites. 8 menuItems.ts admin Invites (invites.read_all). 9 StudentRegisterForm ?invite handling. 10 tsc, eslint, lint:css, test:api, next build --webpack. 11 progress.md, activeContext.md; no commit, no live check.

## EXECUTED 2026-12-18: R3 invites frontend checklist items 1-11 (frontend repo, uncommitted)
tsc clean, 73 node tests (was 62), lint 0 errors / 7 old warnings, lint:css 0 errors, next build ok. Notes: Notice has no info tone (success/warning used); pagination total computed in InvitesList; register page wrapped in Suspense. Next: /riper review on user command.

## REVIEW 2026-12-18: R3 invites frontend. Verdict: matches plan with 5 noted deviations (no info Notice tone, computed pagination total, admin view hides create/cancel, Suspense on register page, WhatsApp wording). tsc clean, 73 tests, lint:css 0 errors, build lists /admin/invites, /instructor/invites, /register. Awaiting accept.

## Completed Checklist (R3 invites frontend) 2026-12-18 - review accepted, not committed
Items 1-11 done; 5 deviations accepted; 73 node tests, tsc and build pass. Nothing in flight. Next on user command: commit/push the frontend, live check, payout period plan, R3b, R5.

## PLAN DRAFT 2026-12-18 (user /riper plan): configurable payout period
User answers: schedule set on an admin screen (tbl_setting, applies from next run, no restart); periods weekly, fortnightly, monthly. Settings payout_period, payout_weekday (1-7), payout_month_day (1-28); hour stays env PAYOUT_BATCH_HOUR; tbl_payout_batch.friday_date column kept (additive only), meaning the run date; wording Friday -> payout day in UI/docs. Fortnightly = chosen weekday and no batch in the last 13 days. Cap key name kept, applies per batch. No checklist recorded until approved; full draft is in the chat reply.

## Approved Checklist (2026-12-18, user "Approved, start with /riper execute") -- configurable payout period (both repos)
Decisions: schedule in tbl_setting (payout_period weekly|fortnightly|monthly default weekly, payout_weekday 1-7 default 5, payout_month_day 1-28 default 1), edited on /admin/payouts, applies from next run; hour stays env PAYOUT_BATCH_HOUR; tbl_payout_batch.friday_date kept (= run date); cap key name kept, per batch; routes GET/PUT /api/payouts/schedule (payouts.read_all / payouts.manage, no new permissions); Friday wording -> payout day.
Backend: 1 docs/commission_api.md. 2 commission/852 seed. 3 commission/667 fnc_get_payout_schedule + 668 spo_payout_schedule_set (reasons period_invalid, weekday_invalid, month_day_invalid; audit). 4 models/payout.go. 5 payout_service.go Get/SetPayoutSchedule + commission_errors.go. 6 commission_jobs.go due check reads schedule. 7 controller + routes. 8 tests. 9 apply SQL, go build, vet, REQUIRE_DB=1 go test (baseline 249).
Frontend: 10 types/payout.ts + payoutService.ts. 11 commissionErrors.ts wording + node tests. 12 payouts/SchedulePanel in BatchesList; Friday wording -> payout day. 13 tsc, eslint, lint:css, test:api, build.
Records: 14 progress.md, activeContext.md; no commit, no live check.

## EXECUTED 2026-12-18: configurable payout period checklist items 1-14 (both repos, uncommitted)
Backend 259 tests pass (was 249), build/vet clean; frontend tsc clean, 73 node tests, lint 7 old warnings, build ok. Agent choices: weekday/month_day optional (NULL keeps stored) vs doc says required; audit row resource setting, null id; SchedulePanel own payouts.manage check, Save disabled when unchanged; pause panel split into its own Panel; column key renamed to payoutDay. Next: /riper review on user command.

## REVIEW 2026-12-18: configurable payout period. Verdict: matches plan with 7 noted deviations (optional weekday/month_day, audit row shape, SchedulePanel own permission check, Save disabled when unchanged, pause panel split + column key rename, old Friday wording left in main.go startup line and SQL/Go comments, no live check). 259 backend tests, 73 frontend tests, build lists /admin/payouts. Awaiting accept.

## Completed Checklist (configurable payout period) 2026-12-18 - review accepted, not committed
Items 1-14 done; 7 deviations accepted; backend 259 tests, frontend 73. Nothing in flight. Open small follow-up: old Friday wording in cmd/server/main.go startup line and SQL/Go comments. Next on user command: commit/push both repos, live check, R3b, R5.
