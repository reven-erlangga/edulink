<script lang="ts">
  import ChatRoomScreen from '@edulink/mobile-core/ui/organisms/ChatRoomScreen.svelte';
  import { t } from '../lib/i18n.svelte';
  interface Props { f7route?: { params?: Record<string, string> } }
  let { f7route }: Props = $props();
  const roomId = $derived(f7route?.params?.roomId ?? '');
</script>
<ChatRoomScreen
  {roomId}
  backHref="/groups"
  labels={{
    title: t('chat.room_title'), empty: t('chat.empty'), placeholder: t('chat.placeholder'),
    send: t('chat.send'), loading: t('chat.loading'), loadOlder: t('chat.load_older'),
    failed: t('chat.failed'), retry: t('chat.retry'),
    attach: t('chat.attach'), imageLabel: t('chat.image_label'), removeFile: t('chat.remove_file'),
    fileTooLarge: t('chat.file_too_large'), fileUnsupported: t('chat.file_unsupported'),
    uploadFailed: t('chat.upload_failed'),
    errorTitle: t('chat.error_title'),
    errorBody: t('chat.error_body'),
    tapRetry: t('chat.tap_retry'),
  }}
/>
