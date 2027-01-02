import { createHmac } from 'node:crypto';

function decodeBase32(input: string): Buffer {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  const clean = input.replace(/[^A-Z2-7]/gi, '').toUpperCase().replace(/=+$/, '');
  const bytes: number[] = [];
  let buffer = 0;
  let bits = 0;
  for (const ch of clean) {
    const value = alphabet.indexOf(ch);
    if (value < 0) continue;
    buffer = (buffer << 5) | value;
    bits += 5;
    if (bits >= 8) {
      bytes.push((buffer >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }
  return Buffer.from(bytes);
}

/** Minimal TOTP (RFC 6238, HMAC-SHA1) for E2E: compute the current 6-digit code for a base32 secret. */
export function totpNow(secretBase32: string, atMs: number = Date.now(), periodSeconds = 30, digits = 6): string {
  const key = decodeBase32(secretBase32);
  const counter = Math.floor(atMs / 1000 / periodSeconds);
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(counter));
  const digest = createHmac('sha1', key).update(msg).digest();
  const offset = digest[digest.length - 1]! & 0x0f;
  const value =
    ((digest[offset]! & 0x7f) << 24) |
    ((digest[offset + 1]! & 0xff) << 16) |
    ((digest[offset + 2]! & 0xff) << 8) |
    (digest[offset + 3]! & 0xff);
  return String(value % 10 ** digits).padStart(digits, '0');
}

/** A code guaranteed wrong for the current step (either neighbor). */
export function wrongTotp(secretBase32: string, atMs: number = Date.now()): string {
  const good = totpNow(secretBase32, atMs);
  const wrong = good === '000000' ? '111111' : '000000';
  return wrong;
}
