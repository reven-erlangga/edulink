<?php

namespace Tests\Unit;

use App\Models\Tenancy\Tenant\Tenant;
use Tests\TestCase;

class TenantDisplayStatusTest extends TestCase
{
    public function test_display_status_mapping(): void
    {
        $cases = [
            'active' => 'ready',
            'suspended' => 'suspended',
            'provisioning' => 'waiting_admin',
            'failed' => 'waiting_admin',
            'terminated' => 'terminated',
        ];
        foreach ($cases as $status => $expected) {
            $tenant = new Tenant(['status' => $status]);
            $this->assertSame($expected, $tenant->display_status, $status);
        }
    }

    public function test_display_labels_indonesian(): void
    {
        $this->assertSame('Menunggu admin sekolah', Tenant::displayStatusLabel('waiting_admin'));
        $this->assertSame('Siap dipakai', Tenant::displayStatusLabel('ready'));
        $this->assertSame('Dihentikan sementara', Tenant::displayStatusLabel('suspended'));
    }
}
