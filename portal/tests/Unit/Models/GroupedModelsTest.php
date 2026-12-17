<?php

namespace Tests\Unit\Models;

use App\Models\Billing\Invoice\Concerns\HasRelation as InvoiceHasRelation;
use App\Models\Billing\Invoice\Invoice;
use App\Models\Billing\Plan\Plan;
use App\Models\Billing\Subscription\Subscription;
use App\Models\Platform\AuditLog\AuditLog;
use App\Models\Platform\AuditLog\Concerns\HasRelation as AuditLogHasRelation;
use App\Models\Platform\User;
use App\Models\Support\Ticket\Concerns\HasRelation as TicketHasRelation;
use App\Models\Support\Ticket\Concerns\HasScope as TicketHasScope;
use App\Models\Support\Ticket\Ticket;
use App\Models\Support\TicketAttachment\TicketAttachment;
use App\Models\Support\TicketMessage\Concerns\HasRelation as TicketMessageHasRelation;
use App\Models\Support\TicketMessage\TicketMessage;
use App\Models\Tenancy\Tenant\Concerns\HasAttribute as TenantHasAttribute;
use App\Models\Tenancy\Tenant\Tenant;
use App\Models\Tenancy\TenantProvisioningJob;
use Database\Factories\Platform\UserFactory;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Tests\TestCase;

class GroupedModelsTest extends TestCase
{
    public function test_grouped_models_map_to_expected_tables(): void
    {
        $models = [
            Plan::class => 'plans',
            Subscription::class => 'subscriptions',
            Invoice::class => 'invoices',
            Ticket::class => 'tickets',
            TicketMessage::class => 'ticket_messages',
            TicketAttachment::class => 'ticket_attachments',
            Tenant::class => 'tenants',
            TenantProvisioningJob::class => 'tenant_provisioning_jobs',
            User::class => 'platform_users',
            AuditLog::class => 'platform_audit_logs',
        ];

        foreach ($models as $modelClass => $table) {
            $this->assertSame($table, (new $modelClass)->getTable(), $modelClass.' table');
        }
    }

    public function test_ticket_message_and_attachment_only_track_created_at(): void
    {
        $message = new TicketMessage;
        $attachment = new TicketAttachment;

        $this->assertFalse($message->timestamps);
        $this->assertArrayHasKey('created_at', $message->getCasts());
        $this->assertArrayNotHasKey('updated_at', $message->getCasts());

        $this->assertFalse($attachment->timestamps);
        $this->assertArrayHasKey('created_at', $attachment->getCasts());
        $this->assertArrayNotHasKey('updated_at', $attachment->getCasts());

        $this->assertTrue((new Ticket)->timestamps);
    }

    public function test_ticket_status_scopes_bind_expected_values(): void
    {
        $this->assertSame(
            ['open', 'in_progress'],
            Ticket::query()->open()->getBindings()
        );

        $this->assertSame(
            ['urgent', 'open', 'in_progress'],
            Ticket::query()->urgent()->getBindings()
        );

        $this->assertSame(
            ['resolved', 'closed'],
            Ticket::query()->resolved()->getBindings()
        );
    }

    public function test_ticket_relations_point_to_grouped_models(): void
    {
        $ticket = new Ticket;

        $tenant = $ticket->tenant();
        $this->assertInstanceOf(BelongsTo::class, $tenant);
        $this->assertInstanceOf(Tenant::class, $tenant->getRelated());
        $this->assertSame('tenant_id', $tenant->getForeignKeyName());

        $assignee = $ticket->assignee();
        $this->assertInstanceOf(BelongsTo::class, $assignee);
        $this->assertInstanceOf(User::class, $assignee->getRelated());
        $this->assertSame('assigned_to', $assignee->getForeignKeyName());

        $messages = $ticket->messages();
        $this->assertInstanceOf(HasMany::class, $messages);
        $this->assertInstanceOf(TicketMessage::class, $messages->getRelated());
        $this->assertSame('ticket_id', $messages->getForeignKeyName());
    }

    public function test_invoice_and_audit_log_relations_point_to_grouped_models(): void
    {
        $invoice = new Invoice;

        $this->assertInstanceOf(Tenant::class, $invoice->tenant()->getRelated());
        $this->assertSame('tenant_id', $invoice->tenant()->getForeignKeyName());
        $this->assertInstanceOf(Subscription::class, $invoice->subscription()->getRelated());
        $this->assertSame('subscription_id', $invoice->subscription()->getForeignKeyName());

        $actor = (new AuditLog)->actor();
        $this->assertInstanceOf(BelongsTo::class, $actor);
        $this->assertInstanceOf(User::class, $actor->getRelated());
        $this->assertSame('actor_platform_user_id', $actor->getForeignKeyName());
    }

    public function test_tenant_db_name_accessor_matches_db_name_attribute(): void
    {
        $tenant = new Tenant;

        $this->assertNull($tenant->dbName);

        $tenant->setAttribute('db_name', 'edulink_org_demo');

        $this->assertSame('edulink_org_demo', $tenant->dbName);
        $this->assertSame('edulink_org_demo', $tenant->db_name);
    }

    public function test_models_use_expected_concern_traits(): void
    {
        $this->assertContains(InvoiceHasRelation::class, class_uses_recursive(Invoice::class));
        $this->assertContains(TicketHasRelation::class, class_uses_recursive(Ticket::class));
        $this->assertContains(TicketHasScope::class, class_uses_recursive(Ticket::class));
        $this->assertContains(TicketMessageHasRelation::class, class_uses_recursive(TicketMessage::class));
        $this->assertContains(TenantHasAttribute::class, class_uses_recursive(Tenant::class));
        $this->assertContains(AuditLogHasRelation::class, class_uses_recursive(AuditLog::class));
    }

    public function test_auth_provider_uses_platform_user_and_scaffold_user_is_gone(): void
    {
        $this->assertSame(User::class, config('auth.providers.users.model'));
        $this->assertFalse(class_exists('App\\Models\\User'));
    }

    public function test_user_factory_targets_platform_user(): void
    {
        $this->assertSame(User::class, (new UserFactory)->modelName());

        $user = User::factory()->make(['email' => 'test@example.com']);

        $this->assertInstanceOf(User::class, $user);
        $this->assertSame('test@example.com', $user->email);
        $this->assertNotEmpty($user->password_hash);
        $this->assertSame('superadmin', $user->role);
        $this->assertTrue($user->is_active);
    }
}
