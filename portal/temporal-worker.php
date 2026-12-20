<?php

declare(strict_types=1);

use App\Temporal\Activities\ProvisionTenantActivity;
use App\Temporal\Workflows\ClientRegistrationWorkflow;
use Illuminate\Contracts\Console\Kernel;
use Temporal\WorkerFactory;

ini_set('display_errors', 'stderr');

require __DIR__.'/vendor/autoload.php';

$app = require __DIR__.'/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$factory = WorkerFactory::create();
$worker = $factory->newWorker(ClientRegistrationWorkflow::TASK_QUEUE);
$worker->registerWorkflowTypes(ClientRegistrationWorkflow::class);
$worker->registerActivity(ProvisionTenantActivity::class);
$factory->run();
