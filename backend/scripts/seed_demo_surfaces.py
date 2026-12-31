"""Seed demo surface teacher/education (plans/30) — idempoten, per yayasan.

Default menyasar yayasan demo (pooled). Yayasan lain (pooled juga):
  SEED_SUBDOMAIN=yadika SEED_NAME="Yayasan Yadika" ../.venv/bin/python scripts/seed_demo_surfaces.py
membuat org + katalog + sekolah + akun owner/guru/siswa/ortu
(<peran>@<subdomain>.sch.id, password demo-password) bila belum ada.

Isi: kelas 7A Demo di SMP1, guru terhubung ke kelas/matematika,
4 siswa (1 punya akun), orang tua tertaut ke siswa demo,
jadwal Mon–Sab, satu penilaian + satu nilai.
"""
from __future__ import annotations

import asyncio
import os
import uuid
from datetime import date

from argon2 import PasswordHasher
from sqlalchemy import create_engine
from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import async_sessionmaker, create_async_engine

from app.core.config import settings
from app.core.permissions import Role

SLUG = os.environ.get("SEED_SUBDOMAIN", "demo").strip().lower()
NAME = os.environ.get("SEED_NAME") or ("Yayasan Demo EduLink" if SLUG == "demo" else f"Yayasan {SLUG.capitalize()}")
DOMAIN = os.environ.get("SEED_EMAIL_DOMAIN") or f"{SLUG}.sch.id"
PWD = "demo-password"
ph = PasswordHasher()


def bootstrap_session():
    url = settings().migration_url_tenant.replace("+psycopg", "+asyncpg")
    engine = create_async_engine(url)
    return async_sessionmaker(engine, expire_on_commit=False), engine


async def main() -> None:
    make_session, engine = bootstrap_session()
    session = make_session()
    pw_hash = ph.hash(PWD)
    created: list[str] = []
    try:
        async with session.begin():
            org_id = (await session.execute(
                sa_text("SELECT id FROM organizations WHERE slug = :s"), {"s": SLUG})).scalar()
            if not org_id:
                org_id = uuid.uuid4()
                await session.execute(sa_text(
                    "INSERT INTO organizations (id, name, slug, subdomain) VALUES (:id, :n, :s, :s)"),
                    {"id": org_id, "n": NAME, "s": SLUG})
                created.append("organization")

            async def ensure_school(code: str) -> uuid.UUID:
                sid = (await session.execute(
                    sa_text("SELECT id FROM schools WHERE organization_id = :o AND code = :c"),
                    {"o": org_id, "c": code})).scalar()
                if not sid:
                    sid = uuid.uuid4()
                    sname = f"Demo {code} School" if SLUG == "demo" else f"{NAME} {code}"
                    await session.execute(sa_text(
                        "INSERT INTO schools (id, organization_id, name, code, education_level_ids) "
                        "VALUES (:id, :o, :n, :c, '[]')"),
                        {"id": sid, "o": org_id, "n": sname, "c": code})
                    created.append(f"school {code}")
                return sid

            school_id = await ensure_school("SMP1")
            await ensure_school("SD1")
            await ensure_school("SMA1")

            async def ensure_user(email: str, full_name: str, role: Role, role_school_id: uuid.UUID | None,
                                  granted_by: uuid.UUID | None = None) -> uuid.UUID:
                uid = (await session.execute(
                    sa_text("SELECT id FROM users WHERE organization_id = :o AND email = :e"),
                    {"o": org_id, "e": email})).scalar()
                if not uid:
                    uid = uuid.uuid4()
                    await session.execute(sa_text(
                        "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                        "VALUES (:id, :o, :e, :p, :n)"),
                        {"id": uid, "o": org_id, "e": email, "p": pw_hash, "n": full_name})
                    await session.execute(sa_text(
                        "INSERT INTO user_roles (id, organization_id, user_id, role, school_id, granted_by, is_active) "
                        "VALUES (:id, :o, :u, :r, :s, :by, true)"),
                        {"id": uid and uuid.uuid4(), "o": org_id, "u": uid, "r": role.value,
                         "s": role_school_id, "by": granted_by if granted_by is not None else uid})
                    created.append(f"user {email}")
                return uid

            owner_id = await ensure_user(f"owner@{DOMAIN}", "Owner Demo", Role.OWNER, None)
            guru_id = await ensure_user(f"guru@{DOMAIN}", "Wati (guru SMP1)", Role.TEACHER, school_id, owner_id)

            # Tahun akademik SMP1
            ay_id = (await session.execute(
                sa_text("SELECT id FROM academic_years WHERE school_id = :s AND name = '2026/2027'"),
                {"s": school_id})).scalar()
            if not ay_id:
                ay_id = uuid.uuid4()
                await session.execute(sa_text(
                    "INSERT INTO academic_years (id, school_id, name, start_date, end_date, is_active) "
                    "VALUES (:id, :s, '2026/2027', '2026-07-01', '2027-06-30', true)"),
                    {"id": ay_id, "s": school_id})
                created.append("academic_year")

            # Semester Ganjil/Genap mengikuti rentang tahun ajaran (idempoten).
            sem_count = (await session.execute(
                sa_text("SELECT COUNT(*) FROM semesters WHERE academic_year_id = :a"),
                {"a": ay_id})).scalar() or 0
            if int(sem_count) == 0:
                from app.features.academics.period_service import semester_bounds

                bounds = semester_bounds(date(2026, 7, 1), date(2027, 6, 30))
                for idx, (sname, sstart, send) in enumerate(bounds):
                    await session.execute(sa_text(
                        "INSERT INTO semesters (id, academic_year_id, name, start_date, end_date, is_active) "
                        "VALUES (:id, :a, :n, :st, :en, :act)"),
                        {"id": uuid.uuid4(), "a": ay_id, "n": sname,
                         "st": sstart, "en": send, "act": idx == 0})
                created.append("semesters Ganjil/Genap")

            await session.execute(sa_text(
                "INSERT INTO teachers (id, organization_id, user_id, nip, is_active) "
                "VALUES (:id, :o, :u, 'DEMO-GURU-1', true) ON CONFLICT (organization_id, user_id) DO NOTHING"),
                {"id": uuid.uuid4(), "o": org_id, "u": guru_id})

            class_id = (await session.execute(
                sa_text("SELECT id FROM classes WHERE school_id = :s AND academic_year_id = :a AND name = '7A Demo'"),
                {"s": school_id, "a": ay_id})).scalar()
            if not class_id:
                class_id = uuid.uuid4()
                await session.execute(sa_text(
                    "INSERT INTO classes (id, school_id, academic_year_id, name, homeroom_teacher_id, capacity) "
                    "VALUES (:id, :s, :a, '7A Demo', :g, 32)"),
                    {"id": class_id, "s": school_id, "a": ay_id, "g": guru_id})
                created.append("class")

            subject_id = (await session.execute(
                sa_text("SELECT id FROM subjects WHERE organization_id = :o AND code = 'MTK'"),
                {"o": org_id})).scalar()
            if not subject_id:
                subject_id = uuid.uuid4()
                await session.execute(sa_text(
                    "INSERT INTO subjects (id, organization_id, code, name) VALUES (:id, :o, 'MTK', 'Matematika')"),
                    {"id": subject_id, "o": org_id})
                created.append("subject")
            await session.execute(sa_text(
                "INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id, weekly_hours) "
                "VALUES (:id, :s, :c, :sub, :g, 4) ON CONFLICT (class_id, subject_id) DO NOTHING"),
                {"id": uuid.uuid4(), "s": school_id, "c": class_id, "sub": subject_id, "g": guru_id})

            siswa_user_id = await ensure_user(f"siswa@{DOMAIN}", "Siswa Demo", Role.STUDENT, school_id, owner_id)
            # Parent adalah role org-wide (school_id NULL, migrasi 0006) — scoping lewat guardians.
            ortu_user_id = await ensure_user(f"ortu@{DOMAIN}", "Orang Tua Demo", Role.PARENT, None, owner_id)

            students_spec = [
                ("2026001", "Siswa Demo", siswa_user_id),
                ("2026002", "Bella Demo", None),
                ("2026003", "Citra Demo", None),
                ("2026004", "Dimas Demo", None),
            ]
            siswa_student_id = None
            for nis, name, uid in students_spec:
                sid = (await session.execute(
                    sa_text("SELECT id FROM students WHERE organization_id = :o AND nis = :n"),
                    {"o": org_id, "n": nis})).scalar()
                if not sid:
                    sid = uuid.uuid4()
                    await session.execute(sa_text(
                        "INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender, user_id) "
                        "VALUES (:id, :o, :s, :nis, :n, 'L', :u)"),
                        {"id": sid, "o": org_id, "s": school_id, "nis": nis, "n": name, "u": uid})
                    created.append(f"student {nis}")
                if uid == siswa_user_id:
                    siswa_student_id = sid
                await session.execute(sa_text(
                    "INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status) "
                    "VALUES (:id, :s, :st, :c, :a, 'active') "
                    "ON CONFLICT (student_id, academic_year_id, school_id) DO NOTHING"),
                    {"id": uuid.uuid4(), "s": school_id, "st": sid, "c": class_id, "a": ay_id})
            assert siswa_student_id

            guardian_id = (await session.execute(
                sa_text("SELECT id FROM guardians WHERE organization_id = :o AND user_id = :u"),
                {"o": org_id, "u": ortu_user_id})).scalar()
            if not guardian_id:
                guardian_id = uuid.uuid4()
                await session.execute(sa_text(
                    "INSERT INTO guardians (id, organization_id, full_name, user_id, phone, relationship) "
                    "VALUES (:id, :o, 'Orang Tua Demo', :u, '0812000111', 'ibu')"),
                    {"id": guardian_id, "o": org_id, "u": ortu_user_id})
                created.append("guardian")
            await session.execute(sa_text(
                "INSERT INTO student_guardians (id, organization_id, student_id, guardian_id, is_primary) "
                "VALUES (:id, :o, :st, :g, true) ON CONFLICT (student_id, guardian_id) DO NOTHING"),
                {"id": uuid.uuid4(), "o": org_id, "st": siswa_student_id, "g": guardian_id})

            for dow in range(6):
                exists = (await session.execute(sa_text(
                    "SELECT id FROM timetable_slots WHERE class_id = :c AND day_of_week = :d AND teacher_id = :g"),
                    {"c": class_id, "d": dow, "g": guru_id})).scalar()
                if not exists:
                    await session.execute(sa_text(
                        "INSERT INTO timetable_slots (id, school_id, class_id, subject_id, teacher_id, day_of_week, start_time, end_time, room) "
                        "VALUES (:id, :s, :c, :sub, :g, :d, '07:00', '08:30', 'R.7A')"),
                        {"id": uuid.uuid4(), "s": school_id, "c": class_id, "sub": subject_id, "g": guru_id, "d": dow})
            created.append("timetable Mon-Sat (bila belum ada)")

            assessment_id = (await session.execute(
                sa_text("SELECT id FROM assessments WHERE class_id = :c AND title = 'Ulangan Harian 1'"),
                {"c": class_id})).scalar()
            if not assessment_id:
                assessment_id = uuid.uuid4()
                await session.execute(sa_text(
                    "INSERT INTO assessments (id, school_id, class_id, subject_id, title, assessment_type, assessment_date, created_by, category, max_score) "
                    "VALUES (:id, :s, :c, :sub, 'Ulangan Harian 1', 'daily', :d, :g, 'daily', 100)"),
                    {"id": assessment_id, "s": school_id, "c": class_id, "sub": subject_id, "d": date.today(), "g": guru_id})
                created.append("assessment")
            await session.execute(sa_text(
                "INSERT INTO grades (id, assessment_id, student_id, score, graded_by) "
                "VALUES (:id, :a, :st, 88, :g) ON CONFLICT (assessment_id, student_id) DO NOTHING"),
                {"id": uuid.uuid4(), "a": assessment_id, "st": siswa_student_id, "g": guru_id})

        # Katalog platform (pooled: db_name edulink_tenant) — idempoten per subdomain.
        pl = create_engine(settings().database_url_platform)
        with pl.begin() as c:
            c.execute(sa_text(
                "INSERT INTO tenants (id, subdomain, name, db_name, plan_code, status, owner_email, provisioned_at) "
                "VALUES (:id, :sd, :n, 'edulink_tenant', 'enterprise', 'active', :e, now()) "
                "ON CONFLICT (subdomain) DO NOTHING"),
                {"id": str(org_id), "sd": SLUG, "n": NAME, "e": f"owner@{DOMAIN}"})
        pl.dispose()

        print(f"seed surfaces ok — yayasan {SLUG} ({NAME}); dibuat:", ", ".join(created) if created else "(semua sudah ada)")
        print(f"akun: guru@{DOMAIN} | siswa@{DOMAIN} | ortu@{DOMAIN} (password: {PWD})")
        print("kelas: 7A Demo (SMP1), siswa demo NIS 2026001")
    finally:
        await session.close()
        await engine.dispose()


if __name__ == "__main__":
    asyncio.run(main())
