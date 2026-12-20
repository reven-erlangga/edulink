<script lang="ts">
  /**
   * AttendanceOfflineQueue — progressive enhancement for the SSR roll-call form.
   * Normal online submit stays zero-JS (plain POST). This island only:
   *  - intercepts submit while offline → queues payload in localStorage
   *  - flushes the queue (idempotency key per attempt) when back online
   * Server dedupes via attendance_sync_logs (US-20 offline, plans/12).
   */
  type QueueJob = {
    schoolId: string;
    sessionId: string;
    key: string;
    items: Array<{ studentId: string; status: string; recordedAt: string; notes: string | null }>;
    at: number;
  };

  let {
    sessionId,
    schoolId,
    formId = 'attendance-form',
  }: { sessionId: string; schoolId: string; formId?: string } = $props();

  let queued = $state(0);
  let flushing = $state(false);
  let msg = $state('');

  const KEY = 'edulink:att-queue';

  function loadQ(): QueueJob[] {
    try {
      const raw = localStorage.getItem(KEY);
      return raw ? (JSON.parse(raw) as QueueJob[]) : [];
    } catch {
      return [];
    }
  }
  function saveQ(q: QueueJob[]) {
    try {
      localStorage.setItem(KEY, JSON.stringify(q));
    } catch {
      /* storage full/blocked — keep count only */
    }
    queued = q.length;
  }

  function serializeForm(): QueueJob['items'] | null {
    const form = document.getElementById(formId) as HTMLFormElement | null;
    if (!form) return null;
    const fd = new FormData(form);
    const sids = fd.getAll('studentId').map(String);
    const sts = fd.getAll('status').map(String);
    const notes = fd.getAll('note').map(String);
    const now = new Date().toISOString();
    return sids
      .map((sid, i) => ({
        studentId: sid,
        status: sts[i] ?? 'hadir',
        recordedAt: now,
        notes: notes[i] || null,
      }))
      .filter((it) => it.studentId);
  }

  async function flush() {
    if (typeof navigator !== 'undefined' && !navigator.onLine) return;
    if (flushing) return;
    const q = loadQ();
    if (!q.length) return;
    flushing = true;
    const rest: QueueJob[] = [];
    for (const job of q) {
      try {
        const r = await fetch('/api/attendance/sync', {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({
            schoolId: job.schoolId,
            sessionId: job.sessionId,
            idempotencyKey: job.key,
            items: job.items,
          }),
        });
        if (!r.ok) rest.push(job);
      } catch {
        rest.push(job);
      }
    }
    saveQ(rest);
    flushing = false;
    msg = rest.length ? `${rest.length} submission(s) still queued` : 'All queued attendance synced ✓';
  }

  function queueNow() {
    const items = serializeForm();
    if (!items?.length) {
      msg = 'Nothing to queue.';
      return;
    }
    const q = loadQ();
    q.push({ schoolId, sessionId, key: crypto.randomUUID(), items, at: Date.now() });
    saveQ(q);
    msg = `Saved offline (${q.length} queued). Syncs automatically when online.`;
  }

  $effect(() => {
    queued = loadQ().length;
    const form = document.getElementById(formId) as HTMLFormElement | null;
    const onSubmit = (e: Event) => {
      if (typeof navigator !== 'undefined' && !navigator.onLine) {
        e.preventDefault();
        queueNow();
      }
    };
    form?.addEventListener('submit', onSubmit);
    window.addEventListener('online', flush);
    flush();
    return () => {
      form?.removeEventListener('submit', onSubmit);
      window.removeEventListener('online', flush);
    };
  });
</script>

<div class="mt-3 flex flex-wrap items-center gap-2 rounded-lg border border-dashed px-3 py-2 text-sm">
  <span class="text-neutral-500">
    {#if typeof navigator !== 'undefined' && !navigator.onLine}
      Offline — submits will be queued.
    {:else if queued > 0}
      {queued} queued · {flushing ? 'syncing…' : 'will sync automatically'}
    {:else}
      Offline-safe: queue works when the connection drops.
    {/if}
  </span>
  <button type="button" onclick={queueNow} class="rounded-lg border px-3 py-1.5 text-xs">
    Save offline copy
  </button>
  {#if msg}<span class="text-xs text-neutral-500">{msg}</span>{/if}
</div>
