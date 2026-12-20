<script lang="ts">
  import { onMount } from 'svelte';
  import ChatRoomScreen from '@edulink/mobile-core/ui/organisms/ChatRoomScreen.svelte';
  import { getMe, resolveEducationRole } from '../lib/data';
  import { t } from '../lib/i18n.svelte';
  interface Props { f7route?: { params?: Record<string, string> } }
  let { f7route }: Props = $props();
  const roomId = $derived(f7route?.params?.roomId ?? '');
  // Siswa tidak punya halaman daftar grup (langsung ke ruang kelasnya), jadi
  // tombol kembali diarahkan ke Beranda — bukan /groups yang otomatis redirect lagi ke chat.
  let role = $state<'student' | 'parent' | null>(null);
  const backHref = $derived(role === 'student' ? '/' : '/groups');
  onMount(() => {
    void getMe().then((me) => { role = resolveEducationRole(me); }).catch(() => { role = 'parent'; });
  });
</script>
<ChatRoomScreen
  {roomId}
  {backHref}
  labels={{
    title: t('chat.title'), empty: t('chat.empty'), placeholder: t('chat.placeholder'),
    send: t('chat.send'), loading: t('chat.loading'), loadOlder: t('chat.load_older'),
    failed: t('chat.failed'), retry: t('common.retry'),
    attach: t('chat.attach'), imageLabel: t('chat.send_image'), removeFile: t('chat.remove_file'),
    fileTooLarge: t('chat.file_too_large'), fileUnsupported: t('chat.file_unsupported'),
    uploadFailed: t('chat.upload_failed'),
    errorTitle: t('chat.error_title'), errorBody: t('chat.error_body'), tapRetry: t('common.tap_retry'),
  }}
/>
