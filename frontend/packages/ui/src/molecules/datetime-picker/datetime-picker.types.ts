export type DateTimeMode = 'date' | 'time' | 'datetime' | 'range';

export interface DateTimePickerStrings {
  /** Nama bulan Jan–Des */
  months: string[];
  /** Nama hari mulai Senin (7 item) */
  weekdays: string[];
  apply: string;
  clear: string;
  /** placeholder saat mulai rentang belum dipilih */
  rangeHint: string;
}

export const DATETIME_STRINGS_ID: DateTimePickerStrings = {
  months: ['Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni', 'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'],
  weekdays: ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'],
  apply: 'Terapkan',
  clear: 'Bersihkan',
  rangeHint: 'Pilih tanggal mulai, lalu tanggal selesai',
};

export const DATETIME_STRINGS_EN: DateTimePickerStrings = {
  months: ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'],
  weekdays: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'],
  apply: 'Apply',
  clear: 'Clear',
  rangeHint: 'Pick a start date, then an end date',
};
