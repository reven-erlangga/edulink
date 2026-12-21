<!--
  COMPONENT · DiscussionForum (Svelte 5 Runes)
  Forum Tanya-Jawab Interaktif per Topik Materi & Tugas
-->
<script lang="ts">
  import type { DiscussionThread, DiscussionMessage } from '@/lib/mock/academic-lms';
  import { pageStrings } from '@/lib/i18n';

  interface Props {
    threads: DiscussionThread[];
    activeThreadId?: string;
    currentUserRole?: 'teacher' | 'student';
    currentUserName?: string;
    /** Bahasa UI komponen ('id' default — seluruh label dari kamus ini). */
    locale?: 'id' | 'en';
  }

  let {
    threads: initialThreads,
    activeThreadId,
    currentUserRole = 'teacher',
    currentUserName = 'Ratna Sari, M.Pd.',
    locale = 'id',
  }: Props = $props();

  const STR = $derived(pageStrings(locale, 'comp-discussion-forum'));

  let threads = $state<DiscussionThread[]>([...initialThreads]);
  let selectedThread = $state<DiscussionThread>(
    threads.find((t) => t.id === activeThreadId) || threads[0]
  );

  let newReply = $state('');
  let isVerifiedAnswer = $state(currentUserRole === 'teacher');

  function handleSendReply() {
    if (!newReply.trim()) return;

    const message: DiscussionMessage = {
      id: `msg-${Date.now()}`,
      authorId: currentUserRole === 'teacher' ? 'tch-001' : 'std-me',
      authorName: currentUserName,
      role: currentUserRole,
      createdAt: STR.justNow,
      content: newReply.trim(),
      likes: 0,
      isTeacherAnswer: currentUserRole === 'teacher' && isVerifiedAnswer,
    };

    selectedThread.messages = [...selectedThread.messages, message];
    newReply = '';

    // sync main list
    threads = threads.map((t) => (t.id === selectedThread.id ? { ...selectedThread } : t));
  }

  function likeMessage(msgId: string) {
    selectedThread.messages = selectedThread.messages.map((m) =>
      m.id === msgId ? { ...m, likes: m.likes + 1 } : m
    );
  }
</script>

<div class="space-y-6">
  <!-- Forum Header -->
  <div class="flex flex-col gap-3 rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs sm:flex-row sm:items-center sm:justify-between">
    <div>
      <div class="flex items-center gap-2">
        <h2 class="text-lg font-bold text-neutral-900">{STR.title}</h2>
        <span class="rounded bg-blue-50 px-2 py-0.5 text-xs font-semibold text-blue-700">
          {STR.badge}
        </span>
      </div>
      <p class="text-xs text-neutral-500 mt-0.5">
        {STR.subtitle}
      </p>
    </div>

    <!-- Toggle Role simulation -->
    <div class="inline-flex rounded-lg bg-neutral-100 p-1">
      <button
        onclick={() => {
          currentUserRole = 'teacher';
          currentUserName = 'Ratna Sari, M.Pd.';
          isVerifiedAnswer = true;
        }}
        class={`rounded-md px-2.5 py-1 text-xs font-semibold transition-all ${
          currentUserRole === 'teacher' ? 'bg-neutral-0 text-neutral-900 shadow-xs' : 'text-neutral-500'
        }`}
      >
        {STR.teacherMode}
      </button>
      <button
        onclick={() => {
          currentUserRole = 'student';
          currentUserName = 'Ahmad Fauzi';
          isVerifiedAnswer = false;
        }}
        class={`rounded-md px-2.5 py-1 text-xs font-semibold transition-all ${
          currentUserRole === 'student' ? 'bg-neutral-0 text-neutral-900 shadow-xs' : 'text-neutral-500'
        }`}
      >
        {STR.studentMode}
      </button>
    </div>
  </div>

  <div class="grid grid-cols-12 gap-6">
    <!-- Thread List Sidebar -->
    <div class="col-span-12 lg:col-span-4 space-y-3">
      <h3 class="text-xs font-bold uppercase tracking-wider text-neutral-500">{STR.openTopics}</h3>
      <div class="space-y-2">
        {#each threads as th}
          <button
            onclick={() => (selectedThread = th)}
            class={`w-full text-left rounded-xl border p-4 transition-all cursor-pointer ${
              selectedThread.id === th.id
                ? 'border-blue-600 bg-blue-50/40 ring-1 ring-blue-600 shadow-xs'
                : 'border-neutral-200 bg-neutral-0 hover:border-neutral-300'
            }`}
          >
            <div class="flex items-center gap-1.5 text-[11px] font-bold text-neutral-500">
              <span class={`rounded px-1.5 py-0.5 text-[10px] ${
                th.targetType === 'material' ? 'bg-blue-100 text-blue-800' : 'bg-amber-100 text-amber-800'
              }`}>
                {th.targetType === 'material' ? STR.labelMaterial : STR.labelAssignment}
              </span>
              <span class="truncate">{th.targetTitle}</span>
            </div>

            <h4 class="mt-2 text-sm font-bold text-neutral-900 line-clamp-2">{th.questionTitle}</h4>

            <div class="mt-3 flex items-center justify-between text-xs text-neutral-400 border-t border-neutral-100 pt-2">
              <span>{th.askedBy}</span>
              <span>{th.messages.length} {STR.repliesSuffix}</span>
            </div>
          </button>
        {/each}
      </div>
    </div>

    <!-- Thread Conversation View -->
    <div class="col-span-12 lg:col-span-8 space-y-4">
      <!-- Question Topic Banner -->
      <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-5 shadow-xs">
        <div class="flex items-center gap-2 text-xs text-neutral-500">
          <span class="font-bold text-blue-600">{selectedThread.courseName}</span>
          <span>•</span>
          <span>{STR.referencePrefix} {selectedThread.targetTitle}</span>
        </div>
        <h3 class="mt-2 text-base font-bold text-neutral-900">{selectedThread.questionTitle}</h3>
        <p class="text-[11px] text-neutral-400 mt-1">{STR.askedByPrefix} {selectedThread.askedBy} · {selectedThread.askedAt}</p>
      </div>

      <!-- Messages Stream -->
      <div class="space-y-3">
        {#each selectedThread.messages as msg}
          <div
            class={`rounded-xl border p-4.5 transition-all shadow-xs ${
              msg.isTeacherAnswer
                ? 'border-emerald-300 bg-emerald-50/40 ring-1 ring-emerald-300'
                : msg.role === 'teacher'
                ? 'border-blue-200 bg-blue-50/30'
                : 'border-neutral-200 bg-neutral-0'
            }`}
          >
            <div class="flex items-start justify-between gap-3">
              <div class="flex items-center gap-2.5">
                <div
                  class={`size-8 rounded-full flex items-center justify-center text-xs font-bold ${
                    msg.role === 'teacher' ? 'bg-emerald-600 text-white' : 'bg-neutral-200 text-neutral-700'
                  }`}
                >
                  {msg.authorName.charAt(0)}
                </div>
                <div>
                  <div class="flex items-center gap-2">
                    <span class="text-xs font-bold text-neutral-900">{msg.authorName}</span>
                    {#if msg.role === 'teacher'}
                      <span class="rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] font-bold text-emerald-800">
                        {STR.teacherBadge}
                      </span>
                    {:else}
                      <span class="rounded bg-neutral-100 px-1.5 py-0.5 text-[10px] font-medium text-neutral-600">
                        {STR.studentBadge}
                      </span>
                    {/if}
                  </div>
                  <span class="text-[10px] text-neutral-400">{msg.createdAt}</span>
                </div>
              </div>

              {#if msg.isTeacherAnswer}
                <span class="inline-flex items-center gap-1 rounded-full bg-emerald-600 px-2.5 py-0.5 text-[11px] font-bold text-white shadow-xs">
                  <svg class="size-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7" />
                  </svg>
                  {STR.verifiedAnswer}
                </span>
              {/if}
            </div>

            <!-- Content -->
            <p class="mt-3 text-xs leading-relaxed text-neutral-800">{msg.content}</p>

            <!-- Actions: Like -->
            <div class="mt-3 flex items-center justify-end border-t border-neutral-100/80 pt-2">
              <button
                onclick={() => likeMessage(msg.id)}
                class="inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs text-neutral-500 hover:bg-neutral-100 cursor-pointer"
              >
                <svg class="size-3.5 text-neutral-400 hover:text-red-500" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M14 10h4.764a2 2 0 011.789 2.894l-3.5 7A2 2 0 0115.263 21h-4.017c-.163 0-.326-.02-.485-.06L7 20m7-10V5a2 2 0 00-2-2h-.095c-.5 0-.905.405-.905.905 0 .714-.211 1.412-.608 2.006L7 11v9m7-10h-2M7 20H5a2 2 0 01-2-2v-6a2 2 0 012-2h2.5" />
                </svg>
                <span>{STR.helpful} ({msg.likes})</span>
              </button>
            </div>
          </div>
        {/each}
      </div>

      <!-- Reply Box -->
      <div class="rounded-xl border border-neutral-200 bg-neutral-0 p-4 shadow-xs space-y-3">
        <div class="flex items-center justify-between">
          <label class="block text-xs font-bold text-neutral-700">{STR.replyLabel}</label>
          {#if currentUserRole === 'teacher'}
            <label class="flex items-center gap-1.5 text-xs font-semibold text-emerald-700 cursor-pointer">
              <input type="checkbox" bind:checked={isVerifiedAnswer} class="rounded text-emerald-600" />
              {STR.verifiedCheckbox}
            </label>
          {/if}
        </div>

        <textarea
          bind:value={newReply}
          rows={3}
          placeholder={`${STR.replyPlaceholderAs} ${currentUserName}...`}
          class="w-full rounded-lg border border-neutral-200 p-3 text-xs text-neutral-900 focus:border-blue-500 focus:outline-hidden"
        ></textarea>

        <div class="flex justify-end">
          <button
            onclick={handleSendReply}
            class="rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-blue-700 cursor-pointer"
          >
            {STR.sendReply}
          </button>
        </div>
      </div>
    </div>
  </div>
</div>
