<!-- ORGANISM · ChatRoomView — tampilan ruang chat reusable (guru & education), teks + lampiran. -->
<script lang="ts">
  import { fmtFileSize, fmtShortDateTime, initialsOf } from '../../format';
  import { ApiError } from '../../api';
  import { toast } from '../../toast.svelte';
  import {
    CHAT_ACCEPT,
    CHAT_ALLOWED_MIME,
    MAX_CHAT_FILE_BYTES,
    uploadChatAttachment,
    type ChatAttachment,
    type ChatMessageItem,
  } from '../../chat-api';

  interface Props {
    messages: ChatMessageItem[];
    loading?: boolean;
    hasMore?: boolean;
    sending?: boolean;
    emptyText: string;
    placeholder: string;
    sendLabel: string;
    loadingText: string;
    loadOlderLabel: string;
    attachLabel?: string;
    imageLabel?: string;
    removeFileLabel?: string;
    fileTooLargeText?: string;
    fileUnsupportedText?: string;
    uploadFailedText?: string;
    failedText?: string;
    animateIds?: string[];
    onSend: (body: string, attachment?: ChatAttachment | null) => Promise<boolean> | boolean | void;
    onLoadMore?: () => void;
  }

  let {
    messages,
    loading = false,
    hasMore = false,
    sending = false,
    emptyText,
    placeholder,
    sendLabel,
    loadingText,
    loadOlderLabel,
    attachLabel = 'Lampirkan file',
    imageLabel = 'Kirim gambar',
    removeFileLabel = 'Hapus lampiran',
    fileTooLargeText = 'Ukuran file maksimal 5 MB.',
    fileUnsupportedText = 'Tipe file tidak didukung.',
    uploadFailedText = 'Gagal mengunggah file. Coba lagi.',
    failedText = 'Gagal mengirim pesan. Coba lagi.',
    animateIds = [],
    onSend,
    onLoadMore = undefined,
  }: Props = $props();

  let draft = $state('');
  let busy = $state(false);
  let listEl: HTMLDivElement | undefined = $state();
  let fileInput = $state<HTMLInputElement>();
  let imageInput = $state<HTMLInputElement>();
  let selectedFile = $state<File | null>(null);
  let previewUrl = $state('');

  const locked = $derived(busy || sending);
  const canSend = $derived((draft.trim().length > 0 || selectedFile !== null) && !locked);

  let didInitialScroll = false;
  let firstMessageId = '';
  let lastMessageKey = '';
  let previousScrollHeight = 0;

  function prefersReducedMotion(): boolean {
    return (
      typeof window !== 'undefined' &&
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches
    );
  }

  $effect(() => {
    const count = messages.length;
    const firstId = messages[0]?.id ?? '';
    const last = messages[count - 1];
    const lastKey = `${last?.id ?? ''}:${last?.attachments?.length ?? 0}`;
    const el = listEl;
    if (!el) return;
    if (count === 0) {
      didInitialScroll = false;
      firstMessageId = '';
      lastMessageKey = '';
      previousScrollHeight = 0;
      return;
    }
    const wasInitialized = didInitialScroll;
    const prevFirstId = firstMessageId;
    const prevLastKey = lastMessageKey;
    firstMessageId = firstId;
    lastMessageKey = lastKey;
    if (!wasInitialized) {
      didInitialScroll = true;
      el.scrollTop = el.scrollHeight;
      previousScrollHeight = el.scrollHeight;
      return;
    }
    // Memuat pesan lama (prepend): jaga posisi baca pengguna, jangan lompat ke bawah.
    if (prevFirstId && firstId !== prevFirstId && lastKey === prevLastKey) {
      const delta = el.scrollHeight - previousScrollHeight;
      if (delta > 0) el.scrollTop += delta;
      previousScrollHeight = el.scrollHeight;
      return;
    }
    previousScrollHeight = el.scrollHeight;
    if (lastKey === prevLastKey) return;
    // Pesan baru: gulir halus ke bawah agar animasi bubble masuk terasa mulus.
    requestAnimationFrame(() => {
      if (!listEl) return;
      const top = listEl.scrollHeight;
      if (prefersReducedMotion()) listEl.scrollTop = top;
      else listEl.scrollTo({ top, behavior: 'smooth' });
    });
  });

  $effect(() => {
    const url = previewUrl;
    return () => {
      if (url) URL.revokeObjectURL(url);
    };
  });

  function clearAttachment(): void {
    selectedFile = null;
    previewUrl = '';
    if (fileInput) fileInput.value = '';
    if (imageInput) imageInput.value = '';
  }

  function onFileChange(e: Event): void {
    const input = e.target as HTMLInputElement;
    const f = input.files?.[0] ?? null;
    if (!f) return;
    if (!CHAT_ALLOWED_MIME.has(f.type)) {
      toast.error(fileUnsupportedText);
      input.value = '';
      return;
    }
    if (f.size > MAX_CHAT_FILE_BYTES) {
      toast.error(fileTooLargeText);
      input.value = '';
      return;
    }
    selectedFile = f;
    previewUrl = f.type.startsWith('image/') ? URL.createObjectURL(f) : '';
  }

  async function submit(): Promise<void> {
    const body = draft.trim();
    if ((!body && !selectedFile) || locked) return;
    busy = true;
    let attachment: ChatAttachment | null = null;
    if (selectedFile) {
      try {
        attachment = await uploadChatAttachment(selectedFile);
      } catch (e) {
        toast.error(e instanceof ApiError ? e.message || uploadFailedText : uploadFailedText);
        busy = false;
        return;
      }
    }
    try {
      const ok = await onSend(body, attachment);
      if (ok === false) {
        toast.error(failedText);
      } else {
        draft = '';
        clearAttachment();
      }
    } catch {
      toast.error(failedText);
    }
    busy = false;
  }

  function onKeydown(e: KeyboardEvent): void {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      void submit();
    }
  }
</script>

<div class="chat-shell">
  {#if hasMore && onLoadMore}
    <button type="button" class="chat-older" onclick={onLoadMore} disabled={loading}>{loading ? loadingText : loadOlderLabel}</button>
  {/if}
  <div class="chat-list" class:has-messages={messages.length > 0} bind:this={listEl} aria-live="polite" aria-busy={loading}>
    {#if loading && messages.length === 0}
      <div class="chat-skeletons" aria-label={loadingText}>
        <div class="edu-skeleton" style="height:48px;width:62%"></div>
        <div class="edu-skeleton" style="height:48px;width:54%;margin-left:auto"></div>
        <div class="edu-skeleton" style="height:48px;width:70%"></div>
      </div>
    {:else if messages.length === 0}
      <div class="chat-empty">
        <span class="chat-empty-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
        </span>
        <span>{emptyText}</span>
      </div>
    {:else}
      {#each messages as m (m.id)}
        <div class="chat-row" class:mine={m.mine} class:chat-row-enter={animateIds.includes(m.id)} data-mine={m.mine}>
          {#if !m.mine}
            <span class="chat-avatar" aria-hidden="true">
              {#if m.senderPhotoUrl}
                <img src={m.senderPhotoUrl} alt="" loading="lazy" />
              {:else}
                {initialsOf(m.senderName) || '?'}
              {/if}
            </span>
          {/if}
          <div class="chat-bubble" class:mine={m.mine} class:has-media={(m.attachments?.length ?? 0) > 0}>
            {#if !m.mine}
              <span class="chat-sender">{m.senderName}</span>
            {/if}
            {#if m.attachments?.length}
              <span class="chat-attachments">
                {#each m.attachments as a (a.id || a.url)}
                  {#if a.mime.startsWith('image/')}
                    <a class="chat-media-link" href={a.url} target="_blank" rel="noopener" aria-label={a.name}>
                      <img class="chat-media" src={a.url} alt={a.name} loading="lazy" />
                    </a>
                  {:else}
                    <a class="chat-file" href={a.url} target="_blank" rel="noopener" download={a.name}>
                      <span class="chat-file-icon" aria-hidden="true">
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/></svg>
                      </span>
                      <span class="chat-file-info">
                        <span class="chat-file-name">{a.name}</span>
                        <span class="chat-file-size">{fmtFileSize(a.size)}</span>
                      </span>
                    </a>
                  {/if}
                {/each}
              </span>
            {/if}
            {#if m.body}<span class="chat-body">{m.body}</span>{/if}
            <span class="chat-time">{fmtShortDateTime(m.createdAt, '')}</span>
          </div>
          {#if m.mine}
            <span class="chat-avatar chat-avatar-mine" aria-hidden="true">
              {#if m.senderPhotoUrl}
                <img src={m.senderPhotoUrl} alt="" loading="lazy" />
              {:else}
                {initialsOf(m.senderName) || '?'}
              {/if}
            </span>
          {/if}
        </div>
      {/each}
    {/if}
  </div>
  <form class="chat-composer" onsubmit={(e) => { e.preventDefault(); void submit(); }}>
    {#if selectedFile}
      <div class="chat-attach-preview">
        {#if previewUrl}
          <img class="chat-attach-thumb" src={previewUrl} alt={selectedFile.name} />
        {:else}
          <span class="chat-attach-icon" aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/></svg>
          </span>
        {/if}
        <span class="chat-attach-info">
          <span class="chat-attach-name">{selectedFile.name}</span>
          <span class="chat-attach-size">{fmtFileSize(selectedFile.size)}</span>
        </span>
        <button type="button" class="chat-attach-remove" aria-label={removeFileLabel} title={removeFileLabel} onclick={clearAttachment} disabled={locked}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M18 6L6 18M6 6l12 12"/></svg>
        </button>
      </div>
    {/if}
    <div class="chat-compose-row">
      <button type="button" class="chat-image-btn" aria-label={imageLabel} title={imageLabel} disabled={locked} onclick={() => imageInput?.click()}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="3"/><circle cx="8.5" cy="9.5" r="1.5"/><path d="M21 15l-4.5-4.5L7 20"/></svg>
      </button>
      <input
        bind:this={imageInput}
        class="chat-file-input chat-image-input"
        type="file"
        accept="image/*"
        aria-label={imageLabel}
        onchange={onFileChange}
        tabindex="-1"
      />
      <button type="button" class="chat-attach-btn" aria-label={attachLabel} title={attachLabel} disabled={locked} onclick={() => fileInput?.click()}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"/></svg>
      </button>
      <input
        bind:this={fileInput}
        class="chat-file-input"
        type="file"
        accept={CHAT_ACCEPT}
        aria-label={attachLabel}
        onchange={onFileChange}
        tabindex="-1"
      />
      <textarea
        class="chat-input"
        rows="1"
        bind:value={draft}
        placeholder={placeholder}
        aria-label={placeholder}
        onkeydown={onKeydown}
        disabled={locked}
      ></textarea>
      <button type="submit" class="chat-send" aria-label={sendLabel} disabled={!canSend}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 2L11 13M22 2l-7 20-4-9-9-4z"/></svg>
      </button>
    </div>
  </form>
</div>
