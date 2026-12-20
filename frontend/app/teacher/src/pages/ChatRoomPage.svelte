<script lang="ts">
  import ChatRoomScreen from '@edulink/mobile-core/ui/organisms/ChatRoomScreen.svelte';
  interface Props { f7route?: { params?: Record<string, string> } }
  let { f7route }: Props = $props();
  const roomId = $derived(f7route?.params?.roomId ?? '');
</script>
<ChatRoomScreen
  {roomId}
  backHref="/groups"
  labels={{
    title: 'Grup Kelas', empty: 'Belum ada pesan. Mulai percakapan.', placeholder: 'Tulis pesan…',
    send: 'Kirim', loading: 'Memuat pesan…', loadOlder: 'Muat pesan lama',
    failed: 'Gagal memuat pesan.', retry: 'Coba lagi',
    attach: 'Lampirkan file', imageLabel: 'Kirim gambar', removeFile: 'Hapus lampiran',
    fileTooLarge: 'Ukuran file maksimal 5 MB.', fileUnsupported: 'Tipe file tidak didukung.',
    uploadFailed: 'Gagal mengunggah file. Coba lagi.',
    errorTitle: 'Gagal memuat pesan',
    errorBody: 'Periksa koneksi internetmu, lalu ketuk halaman ini untuk mencoba lagi.',
    tapRetry: 'Ketuk untuk mencoba lagi',
  }}
/>
