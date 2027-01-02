<?php

namespace Tests\Unit\Support;

use App\Support\Audit\PiiMasker;
use PHPUnit\Framework\TestCase;

class PiiMaskerTest extends TestCase
{
    public function test_it_redacts_secrets_and_masks_pii(): void
    {
        $masked = PiiMasker::mask([
            'password' => 'super-secret',
            'access_token' => 'token-value',
            'activation_code' => 'EDU-123',
            'email' => 'ani@demo.sch.id',
            'full_name' => 'Ani Lestari',
            'phone' => '+6281234567890',
            'nik' => '3201010101010001',
            'role' => 'operator',
            'status_code' => 200,
            'nested' => [
                'refresh_token' => 'refresh-value',
                'email' => 'budi@demo.sch.id',
            ],
        ]);

        $this->assertSame(PiiMasker::REDACTED, $masked['password']);
        $this->assertSame(PiiMasker::REDACTED, $masked['access_token']);
        $this->assertSame(PiiMasker::REDACTED, $masked['activation_code']);
        $this->assertSame('a***@***.id', $masked['email']);
        $this->assertSame('A***', $masked['full_name']);
        $this->assertSame('+***7890', $masked['phone']);
        $this->assertSame('***0001', $masked['nik']);
        $this->assertSame('operator', $masked['role']);
        $this->assertSame(200, $masked['status_code']);
        $this->assertSame(PiiMasker::REDACTED, $masked['nested']['refresh_token']);
        $this->assertSame('b***@***.id', $masked['nested']['email']);
    }

    public function test_it_masks_identifiers_inside_lists_and_preserves_plain_text(): void
    {
        $masked = PiiMasker::mask([
            'identifiers' => ['ani@demo.sch.id', '+6281234567890', 'active'],
        ]);

        $this->assertSame(['a***@***.id', '+***7890', 'active'], $masked['identifiers']);
    }

    public function test_it_handles_empty_values_and_invalid_input(): void
    {
        $this->assertNull(PiiMasker::mask(null));
        $this->assertSame('', PiiMasker::maskPii('   '));
        $this->assertSame('n***', PiiMasker::maskEmail('not-an-email'));
        $this->assertSame('***', PiiMasker::maskPhone('1234'));
        $this->assertSame('', PiiMasker::maskName('   '));
    }
}
