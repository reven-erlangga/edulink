<?php

namespace Tests\Feature;

use App\Models\Platform\PortalSetting;
use App\Models\Tenancy\Tenant\Tenant;
use App\Services\SchoolInvitations;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\Schema;
use Illuminate\Support\Str;
use Tests\TestCase;

class SchoolInvitationTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        Schema::dropIfExists('school_invitations');
        Schema::dropIfExists('portal_settings');
        Schema::dropIfExists('tenants');
        Schema::dropIfExists('platform_users');
        Schema::dropIfExists('platform_audit_logs');

        Schema::create('tenants', function (Blueprint $table) {
            $table->string('id')->primary();
            $table->string('subdomain');
            $table->string('name');
            $table->string('status')->default('provisioning');
            $table->string('owner_email')->nullable();
            $table->string('owner_phone')->nullable();
            $table->timestamps();
        });
        Schema::create('school_invitations', function (Blueprint $table) {
            $table->string('id')->primary();
            $table->string('tenant_id');
            $table->string('email');
            $table->string('phone')->nullable();
            $table->string('token_hash');
            $table->dateTime('expires_at');
            $table->dateTime('accepted_at')->nullable();
            $table->dateTime('revoked_at')->nullable();
            $table->string('created_by')->nullable();
            $table->timestamps();
        });
        Schema::create('portal_settings', function (Blueprint $table) {
            $table->string('key')->primary();
            $table->string('value');
            $table->timestamp('updated_at')->nullable();
        });
        Schema::create('platform_audit_logs', function (Blueprint $table) {
            $table->string('id')->primary();
            $table->string('actor_platform_user_id')->nullable();
            $table->string('action');
            $table->string('target_type')->nullable();
            $table->string('target_id')->nullable();
            $table->text('payload')->nullable();
            $table->timestamp('created_at')->nullable();
        });

        PortalSetting::query()->create(['key' => 'invitation_expiry_days', 'value' => '1']);
        PortalSetting::query()->create(['key' => 'max_operators', 'value' => '25']);
    }

    private function tenant(): Tenant
    {
        // Insert via query builder: boot model Tenant memicu trait HasLog yang
        // menulis audit log — tidak diperlukan untuk fixture ini.
        $id = (string) Str::uuid();
        DB::table('tenants')->insert([
            'id' => $id,
            'subdomain' => 'demo',
            'name' => 'Yayasan Demo',
            'status' => 'provisioning',
            'owner_email' => 'admin@demo.sch.id',
            'created_at' => now(),
            'updated_at' => now(),
        ]);

        return (new Tenant)->forceFill(['id' => $id, 'subdomain' => 'demo', 'name' => 'Yayasan Demo', 'status' => 'provisioning', 'owner_email' => 'admin@demo.sch.id']);
    }

    public function test_issue_revokes_previous_and_sets_expiry_from_setting(): void
    {
        Mail::fake();
        $tenant = $this->tenant();
        $service = app(SchoolInvitations::class);

        $first = $service->issue($tenant, 'admin@demo.sch.id', null, null);
        $second = $service->issue($tenant, 'admin@demo.sch.id', null, null);

        $this->assertFalse($first->fresh()->isUsable());
        $this->assertNotNull($first->fresh()->revoked_at);
        $this->assertTrue($second->isUsable());
        $this->assertTrue($second->expires_at->between(now()->addHours(23), now()->addDay()->addHour()));
        Mail::assertSentCount(2);
    }

    public function test_expiry_setting_can_be_changed(): void
    {
        Mail::fake();
        PortalSetting::query()->where('key', 'invitation_expiry_days')->update(['value' => '3']);
        $invitation = app(SchoolInvitations::class)->issue($this->tenant(), 'a@b.id', null, null);

        $this->assertTrue($invitation->expires_at->between(now()->addDays(2), now()->addDays(3)->addHour()));
    }
}
