<?php

namespace App\Services;

use App\Models\Tenancy\Tenant\Tenant;
use App\Models\Tenancy\TenantProvisioningJob;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Str;
use PDO;

/**
 * Tenant provisioner — plans/22 §22.3 (PC-1).
 *
 * Step sequence (idempotent; retry only failed):
 *   validate → create_db → grant_roles → stamp_migrations → seed_local → smoke → finalize
 *
 * Journal: `tenant_provisioning_jobs` (UNIQUE tenant_id + step_key).
 * Audit: `platform_audit_logs`.
 *
 * Konfigurasi (.env portal):
 *
 *   PORTAL_DB_ADMIN_URL           postgresql://postgres:***@127.0.0.1:5432/postgres  (dev)
 *
 *   PORTAL_TENANT_DB_BASE_URL     postgresql://edulink_api:***@127.0.0.1:5432
 *   PROVISIONING_TEMPLATE_DB      edulink_tenant_template
 */
class TenantProvisioner
{
    private const RESERVED = [
        'api', 'www', 'app', 'admin', 'portal', 'mail', 'help', 'docs',
        'blog', 'platform', 'edulink', 'demo', 'test', 'localhost',
    ];

    private const STEPS = [
        'validate', 'create_db', 'grant_roles', 'stamp_migrations',
        'seed_local', 'smoke', 'finalize',
    ];

    /**
     * Nama database dedicated untuk tenant baru — plans/30 ADR-7.
     *
     * Format: edulink_org_{subdomain}_{yyyymmddhhmmss} (UTC) agar unik global
     * bahkan bila slug dipakai ulang. Katalog tenants.db_name adalah satu-satunya
     * sumber lookup saat runtime; backend tidak pernah menurunkan nama ini.
     */
    public static function generateDbName(string $subdomain): string
    {
        $base = 'edulink_org_'.$subdomain.'_'.now()->format('YmdHis');
        $name = $base;
        $suffix = 2;
        while (Tenant::query()->where('db_name', $name)->exists()) {
            $name = $base.'_'.$suffix;
            $suffix++;
        }

        return $name;
    }

    private ?string $ownerPasswordHash = null;

    public function provision(Tenant $tenant, string $ownerPassword = '', ?string $ownerPasswordHash = null): void
    {
        $this->ownerPasswordHash = $ownerPasswordHash;
        $this->seedJournal($tenant);

        foreach (self::STEPS as $step) {
            $job = TenantProvisioningJob::query()
                ->where('tenant_id', $tenant->id)
                ->where('step_key', $step)
                ->firstOrFail();

            if ($job->status === 'done') {
                continue; // resume-safe
            }

            $job->update([
                'status' => 'running',
                'started_at' => now(),
                'attempt' => $job->attempt + 1,
            ]);

            try {
                $this->{'step_'.$step}($tenant, $job, $ownerPassword);
                $job->update(['status' => 'done', 'finished_at' => now(), 'error' => null]);
            } catch (\Throwable $e) {
                $job->update([
                    'status' => 'failed',
                    'finished_at' => now(),
                    'error' => substr((string) $e, 0, 4000),
                ]);
                $tenant->update(['status' => Tenant::STATUS_FAILED]);
                $this->audit($tenant, 'tenant.provisioning.step_failed', [
                    'step' => $step,
                    'error' => substr($e->getMessage(), 0, 500),
                ]);
                throw $e;
            }
        }
    }

    private function seedJournal(Tenant $tenant): void
    {
        foreach (self::STEPS as $step) {
            $exists = TenantProvisioningJob::query()
                ->where('tenant_id', $tenant->id)
                ->where('step_key', $step)
                ->exists();
            if (! $exists) {
                TenantProvisioningJob::query()->create([
                    'tenant_id' => $tenant->id,
                    'step_key' => $step,
                    'status' => 'pending',
                    'context' => [],
                    'created_at' => now(),
                ]);
            }
        }
    }

    // ------------------------------------------------------------- steps
    private function step_validate(Tenant $tenant, TenantProvisioningJob $job, string $pw): void
    {
        $slug = $tenant->subdomain;
        if (! preg_match('/^[a-z][a-z0-9-]{2,40}$/', $slug)) {
            throw new \RuntimeException("slug '{$slug}' tidak valid");
        }
        if (in_array($slug, self::RESERVED, true)) {
            throw new \RuntimeException("slug '{$slug}' adalah reserved word");
        }
        $dup = DB::connection('pgsql')->table('tenants')
            ->where('subdomain', $slug)
            ->where('id', '!=', $tenant->id)
            ->exists();
        if ($dup) {
            throw new \RuntimeException("subdomain '{$slug}' sudah dipakai tenant lain");
        }
    }

    private function step_create_db(Tenant $tenant, TenantProvisioningJob $job, string $pw): void
    {
        $admin = $this->adminPdo();
        $db = $tenant->db_name;

        $stmt = $admin->prepare('SELECT count(*) FROM pg_database WHERE datname = ?');
        $stmt->execute([$db]);
        if ((int) $stmt->fetchColumn() === 0) {
            $template = config('portal.provisioning_template_db');
            $admin->exec('CREATE DATABASE "'.$db.'" TEMPLATE "'.$template.'"');
            $this->audit($tenant, 'tenant.db.created', ['db' => $db]);

            return;
        }

        // existing db: aman hanya jika masih kosong (belum ada organization)
        $orgs = $admin->query('SELECT count(*) FROM "'.$db.'".organizations')->fetchColumn();
        if ((int) $orgs !== 0) {
            throw new \RuntimeException(
                "DB '{$db}' sudah berisi organization ($orgs) — kemungkinan sudah ter-provision"
            );
        }
    }

    private function step_grant_roles(Tenant $tenant, TenantProvisioningJob $job, string $pw): void
    {
        $sqlFile = base_path('..').'/db/init/02-create-roles.sql';
        $contents = file_get_contents($sqlFile);
        $this->tenantAdminPdo($tenant)->exec($contents);
    }

    private function step_stamp_migrations(Tenant $tenant, TenantProvisioningJob $job, string $pw): void
    {
        $template = config('portal.provisioning_template_db');
        $tpl = $this->alembicVersion($template);
        $ver = $this->alembicVersion($tenant->db_name);
        if ($tpl !== $ver) {
            throw new \RuntimeException(
                "template={$tpl} tenant={$ver} — template belum head; jalankan migrate-all lalu retry"
            );
        }
    }

    private function alembicVersion(string $db): string
    {
        // Postgres tidak bisa query lintas-database → connect per-db
        $admin = $this->adminPdo();
        $stmt = $admin->prepare('SELECT datname FROM pg_database WHERE datname = ?');
        $stmt->execute([$db]);
        if (! $stmt->fetchColumn()) {
            throw new \RuntimeException("db '$db' tidak ada");
        }
        $original = $admin->query('SELECT current_database()')->fetchColumn();
        // gunakan db-description: CLOSE lalu re-open satu PDO ke db target
        $c = $this->parseUrl(config('portal.provisioning_admin_url'));
        $dsn = preg_replace('/dbname=[^;]+/', 'dbname='.$db, $c['dsn']);
        $pdo = new PDO($dsn, $c['user'], $c['pass'], [
            PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
        ]);
        $version = $pdo->query('SELECT version_num FROM alembic_tenant')->fetchColumn();
        $pdo = null;
        unset($pdo);

        return (string) $version;
    }

    private function step_seed_local(Tenant $tenant, TenantProvisioningJob $job, string $ownerPassword): void
    {
        $pdo = $this->tenantAdminPdo($tenant);
        $orgId = $tenant->id;

        $stmt = $pdo->prepare(
            'INSERT INTO organizations (id, name, slug, subdomain, is_active) '
            .'VALUES (?, ?, ?, ?, true)'
        );
        $stmt->execute([$orgId, $tenant->name, $tenant->subdomain, $tenant->subdomain]);

        $userId = (string) Str::uuid();
        $stmt = $pdo->prepare(
            'INSERT INTO users (id, organization_id, email, password_hash, full_name) '
            .'VALUES (?, ?, ?, ?, ?)'
        );
        $stmt->execute(
            [$userId, $orgId, $tenant->owner_email, $this->ownerPasswordHash ?? Hash::make($ownerPassword), $tenant->name.' Owner']
        );

        $stmt = $pdo->prepare(
            'INSERT INTO user_roles (id, organization_id, user_id, role, granted_by) '
            ."VALUES (?, ?, ?, 'owner', ?)"
        );
        $stmt->execute([(string) Str::uuid(), $orgId, $userId, $userId]);

        $stmt = $pdo->prepare(
            'INSERT INTO organization_settings (id, organization_id) VALUES (?, ?)'
        );
        $stmt->execute([(string) Str::uuid(), $orgId]);

        $job->update(['context' => ['owner_user_id' => $userId]]);
    }

    private function step_smoke(Tenant $tenant, TenantProvisioningJob $job, string $pw): void
    {
        $pdo = $this->tenantRolePdo($tenant);
        // RLS pin context — runtime role edulink_api
        $stmt = $pdo->prepare("SELECT set_config('app.current_organization', ?, false)");
        $stmt->execute([$tenant->id]);
        $stmt = $pdo->prepare("SELECT set_config('app.accessible_schools', '', false)");
        $stmt->execute();

        $users = (int) $pdo->query('SELECT count(*) FROM users')->fetchColumn();
        $orgs = (int) $pdo->query('SELECT count(*) FROM organizations')->fetchColumn();
        if ($users !== 1 || $orgs !== 1) {
            throw new \RuntimeException("smoke mismatch users={$users} orgs={$orgs}");
        }
    }

    private function step_finalize(Tenant $tenant, TenantProvisioningJob $job, string $pw): void
    {
        DB::connection('pgsql')->table('tenants')->where('id', $tenant->id)->update([
            'status' => Tenant::STATUS_ACTIVE,
            'provisioned_at' => now(),
        ]);
        $tenant->refresh();
        $this->audit($tenant, 'tenant.provisioned', ['subdomain' => $tenant->subdomain]);

        // PC-5 — memastikan trial subscription (basic/premium/enterprise plan)
        app(TenantBilling::class)->ensureTrialSubscription($tenant->id, $tenant->plan_code);
    }

    // ------------------------------------------------- connections (PDO)
    private function parseUrl(string $url): array
    {
        $p = parse_url($url);

        return [
            'dsn' => sprintf(
                'pgsql:host=%s;port=%d;dbname=%s',
                $p['host'] ?? '127.0.0.1',
                $p['port'] ?? 5432,
                ltrim($p['path'] ?? '/postgres', '/')
            ),
            'user' => urldecode($p['user'] ?? 'postgres'),
            'pass' => urldecode($p['pass'] ?? ''),
        ];
    }

    private function adminPdo(): PDO
    {
        $c = $this->parseUrl(config('portal.provisioning_admin_url'));

        return new PDO($c['dsn'], $c['user'], $c['pass'], [
            PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
        ]);
    }

    private function tenantAdminPdo(Tenant $tenant): PDO
    {
        $c = $this->parseUrl(config('portal.provisioning_admin_url'));
        $c['dsn'] = preg_replace('/dbname=[^;]+/', 'dbname='.$tenant->db_name, $c['dsn']);

        return new PDO($c['dsn'], $c['user'], $c['pass'], [
            PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
        ]);
    }

    private function tenantRolePdo(Tenant $tenant): PDO
    {
        [$base, $db] = [$this->parseUrl(config('portal.tenant_db_base_url')), $tenant->db_name];
        $dsn = preg_replace('/dbname=[^;]+/', 'dbname='.$db, $base['dsn']);

        return new PDO($dsn, $base['user'], $base['pass'], [
            PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
        ]);
    }

    private function single(\PDOStatement $result): mixed
    {
        $row = $result->fetchColumn();

        return $row;
    }

    private function audit(Tenant $tenant, string $action, array $payload): void
    {
        DB::connection('pgsql')->table('platform_audit_logs')->insert([
            'id' => (string) Str::uuid(),
            'actor_platform_user_id' => auth()->id(),
            'action' => $action,
            'target_type' => 'tenant',
            'target_id' => $tenant->id,
            'reason' => null,
            'payload' => json_encode($payload),
            'created_at' => now(),
        ]);
    }
}

// env keys yang dibaca config:
// PORTAL_DB_ADMIN_URL · PORTAL_TENANT_DB_BASE_URL · PROVISIONING_TEMPLATE_DB
