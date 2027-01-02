<?php

namespace App\Support\Audit;

/**
 * Recursively removes secrets and masks personal data in audit payloads.
 *
 * Audit rows are append-only and may outlive the account they describe, so
 * passwords, tokens, activation codes, and direct identifiers must never be
 * written verbatim.
 */
final class PiiMasker
{
    public const REDACTED = '[redacted]';

    /** @var list<string> */
    private const SECRET_KEYS = [
        'password', 'passwd', 'pwd', 'passphrase',
        'token', 'access_token', 'refresh_token', 'id_token', 'reset_token',
        'activation_token', 'secret', 'authorization', 'cookie', 'api_key',
        'credential', 'otp', 'hash', 'password_hash', 'code', 'activation_code',
    ];

    /** @var list<string> */
    private const PII_KEYS = [
        'email', 'user_email', 'guardian_email', 'student_email', 'identifier',
        'phone', 'phone_number', 'whatsapp', 'full_name', 'student_name',
        'guardian_name', 'name', 'nik', 'nisn', 'nis', 'address', 'birth_date',
        'birth_place',
    ];

    /**
     * @param  array<string, mixed>|null  $payload
     * @return array<string, mixed>|null
     */
    public static function mask(?array $payload): ?array
    {
        if ($payload === null) {
            return null;
        }

        $masked = [];
        foreach ($payload as $key => $value) {
            if (is_string($key) && self::isSecretKey($key)) {
                $masked[$key] = self::REDACTED;

                continue;
            }
            if (is_string($key) && self::isPiiKey($key)) {
                $masked[$key] = self::maskPiiValue($value);

                continue;
            }
            $masked[$key] = self::maskNested($value);
        }

        return $masked;
    }

    public static function maskEmail(string $email): string
    {
        $at = strrpos($email, '@');
        if ($at === false || $at === 0 || $at === strlen($email) - 1) {
            return self::maskName($email);
        }
        $local = substr($email, 0, $at);
        $domain = substr($email, $at + 1);
        $suffix = '';
        $dot = strrpos($domain, '.');
        if ($dot !== false && $dot < strlen($domain) - 1) {
            $suffix = substr($domain, $dot);
        }

        return mb_substr($local, 0, 1).'***@***'.$suffix;
    }

    public static function maskPhone(string $phone): string
    {
        $trimmed = trim($phone);
        if (strlen($trimmed) <= 4) {
            return '***';
        }
        $prefix = str_starts_with($trimmed, '+') ? '+' : '';

        return $prefix.'***'.substr($trimmed, -4);
    }

    public static function maskName(string $name): string
    {
        $trimmed = trim($name);
        if ($trimmed === '') {
            return '';
        }

        return mb_substr($trimmed, 0, 1).'***';
    }

    public static function maskPii(string $value): string
    {
        $trimmed = trim($value);
        if ($trimmed === '') {
            return '';
        }
        if (str_contains($trimmed, '@')) {
            return self::maskEmail($trimmed);
        }
        if (preg_match_all('/[0-9]/', $trimmed) >= 7) {
            return self::maskPhone($trimmed);
        }

        return self::maskName($trimmed);
    }

    private static function isSecretKey(string $key): bool
    {
        $normalized = self::normalizeKey($key);
        if (in_array($normalized, self::SECRET_KEYS, true)) {
            return true;
        }
        foreach (['token', 'password', 'secret', 'hash', 'credential'] as $suffix) {
            if (str_ends_with($normalized, $suffix)) {
                return true;
            }
        }

        return false;
    }

    private static function isPiiKey(string $key): bool
    {
        return in_array(self::normalizeKey($key), self::PII_KEYS, true);
    }

    private static function normalizeKey(string $key): string
    {
        return str_replace(['-', '.', ' '], '_', strtolower(trim($key)));
    }

    private static function maskPiiValue(mixed $value): mixed
    {
        return is_string($value) ? self::maskPii($value) : $value;
    }

    private static function maskNested(mixed $value): mixed
    {
        if (is_array($value)) {
            $isList = array_is_list($value);
            $out = [];
            foreach ($value as $nestedKey => $nestedValue) {
                if ($isList) {
                    $out[$nestedKey] = self::maskNested($nestedValue);
                } else {
                    $out[$nestedKey] = is_string($nestedKey) && self::isSecretKey($nestedKey)
                        ? self::REDACTED
                        : (is_string($nestedKey) && self::isPiiKey($nestedKey)
                            ? self::maskPiiValue($nestedValue)
                            : self::maskNested($nestedValue));
                }
            }

            return $out;
        }
        if (is_string($value)) {
            // Free-form list values have no key context; mask common direct
            // identifiers defensively while preserving ordinary status text.
            if (str_contains($value, '@') || preg_match_all('/[0-9]/', $value) >= 7) {
                return self::maskPii($value);
            }
        }

        return $value;
    }
}
