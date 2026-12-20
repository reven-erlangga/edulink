/** Helper CSV impor siswa (server-side, zero-JS).
 * Memetakan header Indonesia → StudentImportRowInput, melewati baris error
 * (nomor baris file, header = 1) yang dilaporkan dry-run backend.
 */

const ALIASES: Record<string, string> = {
  nis: 'nis', 'no induk': 'nis', 'no induk siswa': 'nis', 'nomor induk': 'nis', 'nomor induk siswa': 'nis',
  nisn: 'nisn', 'no induk nasional': 'nisn',
  nama: 'full_name', 'nama lengkap': 'full_name', 'nama siswa': 'full_name', fullname: 'full_name', 'full name': 'full_name',
  jk: 'gender', 'l/p': 'gender', 'jenis kelamin': 'gender', kelamin: 'gender', gender: 'gender',
  'tanggal lahir': 'birth_date', 'tgl lahir': 'birth_date', tglahir: 'birth_date', dob: 'birth_date',
  'tempat lahir': 'birth_place', alamat: 'address', agama: 'religion',
  'tahun masuk': 'entry_year', angkatan: 'entry_year',
  kelas: 'class_name', 'nama kelas': 'class_name', rombel: 'class_name',
  'nama ortu': 'guardian_name', 'nama orang tua': 'guardian_name', 'nama wali': 'guardian_name',
  wali: 'guardian_name', 'orang tua': 'guardian_name',
  'hp ortu': 'guardian_phone', 'no hp ortu': 'guardian_phone', 'no hp wali': 'guardian_phone',
  'hp wali': 'guardian_phone', 'telepon ortu': 'guardian_phone', 'telp wali': 'guardian_phone',
  'hp orang tua': 'guardian_phone',
  hubungan: 'guardian_relationship', 'hubungan wali': 'guardian_relationship', relasi: 'guardian_relationship',
};

function norm(h: string): string {
  return (h || '').trim().toLowerCase().replace(/_/g, ' ').replace(/\.+$/, '').replace(/\s+/g, ' ').trim();
}

function split(text: string): string[][] {
  const clean = (text || '').replace(/^\uFEFF/, '');
  if (!clean.trim()) return [];
  const first = clean.split('\n')[0] ?? '';
  const delim = first.split(';').length >= first.split(',').length && first.includes(';') ? ';' : ',';
  const rows: string[][] = [];
  let cur = '', row: string[] = [], q = false;
  for (let i = 0; i < clean.length; i++) {
    const c = clean[i]!;
    if (q) {
      if (c === '"') { if (clean[i + 1] === '"') { cur += '"'; i++; } else q = false; }
      else cur += c;
    } else if (c === '"') q = true;
    else if (c === delim) { row.push(cur); cur = ''; }
    else if (c === '\n') { row.push(cur); rows.push(row); row = []; cur = ''; }
    else if (c !== '\r') cur += c;
  }
  if (cur !== '' || row.length) { row.push(cur); rows.push(row); }
  return rows.filter((r) => r.some((v) => v.trim() !== ''));
}

export function parsePreviewToRows(csvText: string, errorRows: number[]): Array<Record<string, string>> {
  const rows = split(csvText);
  if (rows.length < 2) return [];
  const errSet = new Set(errorRows);
  const headers = rows[0]!.map((h) => ALIASES[norm(h)] ?? '');
  const out: Array<Record<string, string>> = [];
  for (let i = 1; i < rows.length; i++) {
    const lineno = i + 1;
    if (errSet.has(lineno)) continue;
    const cells = rows[i]!;
    const rec: Record<string, string> = {};
    headers.forEach((canon, idx) => {
      if (canon) rec[canon] = (cells[idx] ?? '').trim();
    });
    // backend validate ulang; pastikan shape input
    out.push({
      nis: rec.nis ?? '', full_name: rec.full_name ?? '', gender: rec.gender ?? '',
      birth_date: rec.birth_date ?? '', birth_place: rec.birth_place ?? '',
      address: rec.address ?? '', class_name: rec.class_name ?? '',
      guardian_name: rec.guardian_name ?? '', guardian_phone: rec.guardian_phone ?? '',
      guardian_relationship: rec.guardian_relationship ?? '',
    });
  }
  return out;
}
