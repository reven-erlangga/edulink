// Generate ikon PWA dari public/favicon.svg (dibuat bila belum ada).
// Jalankan: node scripts/generate-pwa-icons.mjs
import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import sharp from 'sharp';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const favicon = join(root, 'public/favicon.svg');

if (!existsSync(favicon)) {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#2456d6"/><text x="32" y="45" font-family="Arial, sans-serif" font-size="36" font-weight="700" fill="#ffffff" text-anchor="middle">E</text></svg>`;
  writeFileSync(favicon, svg);
  console.log('favicon.svg dibuat');
}

const outDir = join(root, 'public/icons');
mkdirSync(outDir, { recursive: true });

await sharp(favicon).resize(192, 192).png().toFile(join(outDir, 'icon-192.png'));
await sharp(favicon).resize(512, 512).png().toFile(join(outDir, 'icon-512.png'));
// Maskable: ikon di atas latar brand dengan padding aman (±20%)
await sharp(favicon)
  .resize(410, 410)
  .extend({ top: 51, bottom: 51, left: 51, right: 51, background: '#2456d6' })
  .png()
  .toFile(join(outDir, 'icon-maskable-512.png'));

console.log('ikon PWA dibuat di public/icons/');
