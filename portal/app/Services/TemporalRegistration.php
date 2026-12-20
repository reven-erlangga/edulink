<?php

namespace App\Services;

use App\Temporal\Workflows\ClientRegistrationWorkflow;
use Illuminate\Support\Facades\Log;
use Temporal\Client\GRPC\ServiceClient;
use Temporal\Client\WorkflowClient;
use Temporal\Client\WorkflowOptions;

/**
 * Client Temporal untuk workflow registrasi client.
 * Dipakai Filament (Create Tenant & Retry) untuk memulai workflow;
 * eksekusi activity dilakukan worker PHP (RoadRunner) terpisah.
 */
class TemporalRegistration
{
    /**
     * @param  array{tenant_id: string, yayasan_name: string, subdomain: string, db_name?: string|null, plan_code?: string|null, owner_email: string, owner_name?: string|null, owner_password_hash: string}  $registration
     */
    public function start(array $registration): bool
    {
        try {
            $client = new WorkflowClient(
                ServiceClient::create((string) config('portal.temporal_address')),
            );

            $stub = $client->newWorkflowStub(
                ClientRegistrationWorkflow::class,
                WorkflowOptions::new()
                    ->withWorkflowId('client-registration-'.$registration['subdomain'])
                    ->withTaskQueue(ClientRegistrationWorkflow::TASK_QUEUE),
            );

            $client->start($stub, $registration);

            return true;
        } catch (\Throwable $e) {
            Log::warning('Temporal: gagal memulai workflow registrasi client', [
                'subdomain' => $registration['subdomain'] ?? null,
                'error' => $e->getMessage(),
            ]);

            return false;
        }
    }
}
