<?php

namespace App\Services;

use App\Models\Tenancy\Tenant\Tenant;

/**
 * Ringkasan sekolah untuk portal: jumlah guru/siswa/wali/admin, tanggal
 * dibuat, aktivitas terakhir — TANPA isi pelajaran (hanya hitungan).
 * Membaca DB tenant secara read-only (pola sama dengan changePlan).
 */
class TenantSummary
{
    /** @return array{teachers:int,students:int,guardians:int,admins:int,last_activity:?string}|null */
    public function for(Tenant $tenant): ?array
    {
        try {
            $adminUrl = config('portal.provisioning_admin_url');
            $p = parse_url($adminUrl);
            $dsn = sprintf('pgsql:host=%s;port=%d;dbname=%s', $p['host'] ?? '127.0.0.1', $p['port'] ?? 5432, $tenant->db_name);
            $pdo = new \PDO($dsn, $p['user'] ?? 'postgres', $p['pass'] ?? 'postgres', [\PDO::ATTR_ERRMODE => \PDO::ERRMODE_EXCEPTION]);

            $count = fn (string $sql) => (int) $pdo->query($sql)->fetchColumn();

            return [
                'teachers' => $count('SELECT count(*) FROM teachers'),
                'students' => $count('SELECT count(*) FROM students WHERE deleted_at IS NULL'),
                'guardians' => $count('SELECT count(*) FROM guardians WHERE deleted_at IS NULL'),
                'admins' => $count(
                    "SELECT count(DISTINCT user_id) FROM user_roles WHERE role IN ('owner','admin','principal','it')"
                ),
                'last_activity' => $pdo->query(
                    'SELECT max(ts) FROM (SELECT created_at AS ts FROM audit_logs UNION ALL SELECT created_at FROM notifications) s'
                )->fetchColumn() ?: null,
            ];
        } catch (\Throwable) {
            return null;
        }
    }
}
