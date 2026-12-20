<!-- ORGANISM · ChatRoomScreen — layar ruang chat lengkap (reusable teacher & education). -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { Page } from 'framework7-svelte';
  import PageHeader from '../molecules/PageHeader.svelte';
  import RetryState from '../molecules/RetryState.svelte';
  import ChatRoomView from './ChatRoomView.svelte';
  import {
    getChatMeId,
    getChatMessages,
    getChatRooms,
    markChatRead,
    sendChatMessage,
    type ChatAttachment,
    type ChatMessageItem,
  } from '../../chat-api';
  import { openChatStream, type ChatEvent } from '../../chat-stream';
  import { getApiConfig } from '../../config';

  interface Labels {
    title: string;
    empty: string;
    placeholder: string;
    send: string;
    loading: string;
    loadOlder: string;
    failed: string;
    retry: string;
    attach?: string;
    imageLabel?: string;
    removeFile?: string;
    fileTooLarge?: string;
    fileUnsupported?: string;
    uploadFailed?: string;
    errorTitle?: string;
    errorBody?: string;
    tapRetry?: string;
  }

  interface Props {
    roomId: string;
    backHref: string;
    labels: Labels;
  }
  let { roomId, backHref, labels }: Props = $props();

  let roomTitle = $state(labels.title);
  let messages = $state<ChatMessageItem[]>([]);
  let loading = $state(true);
  let loadingOlder = $state(false);
  let hasMore = $state(false);
  let sending = $state(false);
  let failed = $state(false);
  let myUserId = $state('');
  let freshIds = $state<string[]>([]);
  const freshTimers = new Map<string, ReturnType<typeof setTimeout>>();

  function markFresh(id: string): void {
    if (!freshIds.includes(id)) freshIds = [...freshIds, id];
    const prev = freshTimers.get(id);
    if (prev) clearTimeout(prev);
    freshTimers.set(id, setTimeout(() => {
      freshIds = freshIds.filter((x) => x !== id);
      freshTimers.delete(id);
    }, 480));
  }

  async function load(): Promise<void> {
    failed = false;
    loading = true;
    try {
      const [rooms, list, uid] = await Promise.all([getChatRooms(), getChatMessages(roomId), getChatMeId()]);
      myUserId = uid;
      roomTitle = rooms.find((r) => r.id === roomId)?.title ?? labels.title;
      messages = list;
      hasMore = list.length >= 50;
      await markChatRead(roomId).catch(() => {});
    } catch {
      failed = true;
    }
    loading = false;
  }

  async function loadOlder(): Promise<void> {
    if (loadingOlder || messages.length === 0) return;
    loadingOlder = true;
    try {
      const older = await getChatMessages(roomId, messages[0].createdAt);
      const seen = new Set(messages.map((m) => m.id));
      messages = [...older.filter((m) => !seen.has(m.id)), ...messages];
      hasMore = older.length >= 50;
    } catch {
      /* abaikan */
    }
    loadingOlder = false;
  }

  async function send(body: string, attachment?: ChatAttachment | null): Promise<boolean> {
    sending = true;
    try {
      const sent = await sendChatMessage(roomId, body, attachment ?? null);
      // SSE bisa lebih dulu tiba: ganti placeholder dengan hasil mutation (mine=true).
      if (messages.some((m) => m.id === sent.id)) {
        messages = messages.map((m) => (m.id === sent.id ? { ...m, ...sent, mine: true } : m));
      } else {
        messages = [...messages, sent];
        markFresh(sent.id);
      }
      await markChatRead(roomId).catch(() => {});
      sending = false;
      return true;
    } catch {
      sending = false;
      return false;
    }
  }

  function incomingFromEvent(event: ChatEvent): ChatMessageItem | null {
    if (!event.id) return null;
    const mine = Boolean(event.sender_user_id && myUserId && event.sender_user_id === myUserId);
    return {
      id: event.id,
      roomId,
      senderUserId: event.sender_user_id ?? '',
      senderName: event.sender_name ?? 'Pengguna',
      senderRole: event.sender_role ?? 'user',
      senderPhotoUrl: event.sender_photo_url ?? null,
      body: event.body ?? '',
      createdAt: event.created_at ?? new Date().toISOString(),
      mine,
      attachments: event.attachments ?? [],
    };
  }

  onMount(() => {
    let cancelled = false;
    let stopStream: (() => void) | null = null;
    let poll: ReturnType<typeof setInterval> | null = null;
    void load().then(() => {
      if (cancelled) return;
      stopStream = openChatStream(getApiConfig(), (event) => {
        if (!event.room_id || event.room_id !== roomId) return;
        if (event.type === 'message.deleted' && event.id) {
          messages = messages.filter((m) => m.id !== event.id);
        } else if (event.type === 'message.created') {
          const incoming = incomingFromEvent(event);
          if (!incoming) return;
          const existing = messages.find((m) => m.id === incoming.id);
          if (existing) {
            messages = messages.map((m) => (m.id === incoming.id ? { ...m, ...incoming, mine: m.mine || incoming.mine } : m));
          } else {
            messages = [...messages, incoming];
            markFresh(incoming.id);
          }
          if (!incoming.mine) void markChatRead(roomId).catch(() => {});
        }
      });
      poll = window.setInterval(() => {
        if (document.visibilityState !== 'visible') return;
        void getChatMessages(roomId).then((list) => {
          const cur = messages.map((m) => `${m.id}:${m.mine ? 1 : 0}`).join(',');
          const next = list.map((m) => `${m.id}:${m.mine ? 1 : 0}`).join(',');
          if (cur !== next) {
            const seen = new Set(messages.map((m) => m.id));
            for (const item of list) if (!seen.has(item.id)) markFresh(item.id);
            messages = list;
          }
        }).catch(() => {});
      }, 15000);
    });
    return () => {
      cancelled = true;
      stopStream?.();
      if (poll) clearInterval(poll);
      for (const timer of freshTimers.values()) clearTimeout(timer);
      freshTimers.clear();
    };
  });
</script>

<Page>
  <div class="chat-screen">
    <PageHeader title={roomTitle} subtitle={labels.title} backHref={backHref} />
    <div class="chat-page-body">
      {#if failed}
        <RetryState
          title={labels.errorTitle ?? 'Gagal memuat pesan'}
          message={labels.errorBody ?? 'Periksa koneksi internetmu, lalu ketuk halaman ini untuk mencoba lagi.'}
          actionLabel={labels.tapRetry ?? 'Ketuk untuk mencoba lagi'}
          onRetry={load}
        />
      {:else}
        <ChatRoomView
          {messages}
          loading={loading || loadingOlder}
          {hasMore}
          {sending}
          emptyText={labels.empty}
          placeholder={labels.placeholder}
          sendLabel={labels.send}
          loadingText={labels.loading}
          loadOlderLabel={labels.loadOlder}
          attachLabel={labels.attach}
          imageLabel={labels.imageLabel}
          removeFileLabel={labels.removeFile}
          fileTooLargeText={labels.fileTooLarge}
          fileUnsupportedText={labels.fileUnsupported}
          uploadFailedText={labels.uploadFailed}
          failedText={labels.failed}
          animateIds={freshIds}
          onSend={send}
          onLoadMore={loadOlder}
        />
      {/if}
    </div>
  </div>
</Page>
