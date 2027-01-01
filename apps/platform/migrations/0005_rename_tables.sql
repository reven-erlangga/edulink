-- Normalize School Admin table names to single words.
-- Fresh databases already create the single-word names in 0004; this migration
-- renames them when 0004 was applied with the earlier multi-word names.

DO $$
BEGIN
    IF to_regclass('public.student_guardians') IS NOT NULL
        AND to_regclass('public.guardians') IS NULL THEN
        ALTER TABLE student_guardians RENAME TO guardians;
    END IF;
    IF to_regclass('public.activation_codes') IS NOT NULL
        AND to_regclass('public.codes') IS NULL THEN
        ALTER TABLE activation_codes RENAME TO codes;
    END IF;
    IF to_regclass('public.ppdb_applications') IS NOT NULL
        AND to_regclass('public.admissions') IS NULL THEN
        ALTER TABLE ppdb_applications RENAME TO admissions;
    END IF;
    IF to_regclass('public.staff_attendances') IS NOT NULL
        AND to_regclass('public.attendances') IS NULL THEN
        ALTER TABLE staff_attendances RENAME TO attendances;
    END IF;
    IF to_regclass('public.teacher_leaves') IS NOT NULL
        AND to_regclass('public.leaves') IS NULL THEN
        ALTER TABLE teacher_leaves RENAME TO leaves;
    END IF;
    IF to_regclass('public.staff_tasks') IS NOT NULL
        AND to_regclass('public.tasks') IS NULL THEN
        ALTER TABLE staff_tasks RENAME TO tasks;
    END IF;
END $$;
