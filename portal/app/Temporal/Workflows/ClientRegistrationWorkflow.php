<?php

declare(strict_types=1);

namespace App\Temporal\Workflows;

use App\Temporal\Activities\ProvisionTenantActivity;
use Temporal\Activity\ActivityOptions;
use Temporal\Common\RetryOptions;
use Temporal\Workflow;
use Temporal\Workflow\WorkflowInterface;
use Temporal\Workflow\WorkflowMethod;

/**
 * Workflow registrasi client (admin portal -> database tenant -> selesai).
 *
 * Workflow code harus deterministik: tidak ada akses DB/network di sini.
 * Semua efek samping didelegasikan ke ProvisionTenantActivity.
 */
#[WorkflowInterface]
class ClientRegistrationWorkflow
{
    public const TASK_QUEUE = 'client-registration';

    #[WorkflowMethod]
    public function execute(array $registration): \Generator
    {
        $activity = Workflow::newActivityStub(
            ProvisionTenantActivity::class,
            ActivityOptions::new()
                ->withStartToCloseTimeout(1800)
                ->withRetryOptions(RetryOptions::new()->withMaximumAttempts(3)),
        );

        return yield $activity->provision($registration);
    }
}
