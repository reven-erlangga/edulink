export interface ImageUploadStrings {
  change: string;
  hint: string;
  uploading: string;
  invalid: string;
  tooBig: string;
  failed: string;
}

export interface ImageUploadProps {
  /** Nama hidden input yang menampung URL hasil upload (terkirim bersama form). */
  name: string;
  /** URL gambar saat ini (preview awal). */
  value?: string | null;
  /** Endpoint server yang menerima `{ dataUrl }` dan membalas `{ url }`. */
  uploadUrl: string;
  label: string;
  strings: ImageUploadStrings;
  /** Sisi terpanjang hasil downscale canvas (px). Default 512. */
  maxDimension?: number;
  /** Ukuran file asli maksimum (MB) sebelum downscale. Default 10. */
  maxSourceMb?: number;
  onChange?: (url: string) => void;
  class?: import('svelte/elements').ClassValue;
}
