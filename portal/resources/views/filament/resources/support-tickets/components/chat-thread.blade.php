@php
    /** @var \App\Models\Support\Ticket\Ticket $ticket */
    $ticket = $getRecord();
    $authUserId = (string) (auth()->id() ?? '');
    $tenantName = $ticket->tenant?->name ?? 'Klien Yayasan';
    $messages = $ticket->messages()->with('attachments')->orderBy('created_at', 'asc')->get();
    $isClosed = in_array($ticket->status, [\App\Models\Support\Ticket\Ticket::STATUS_RESOLVED, \App\Models\Support\Ticket\Ticket::STATUS_CLOSED], true);
@endphp

<div class="chat-container-box" wire:poll.3s="refreshTicket">
    <style>
        .chat-container-box {
            display: flex;
            flex-direction: column;
            gap: 12px;
            width: 100%;
        }
        .chat-header-area {
            display: flex;
            flex-direction: column;
            gap: 6px;
        }
        .chat-subject-line {
            display: flex;
            align-items: center;
            justify-content: space-between;
            gap: 12px;
            flex-wrap: wrap;
        }
        .chat-subject-title {
            font-size: 1.05rem;
            font-weight: 700;
            color: var(--bc, inherit);
            margin: 0;
            line-height: 1.35;
        }
        .chat-badges-wrap {
            display: flex;
            align-items: center;
            gap: 6px;
        }
        .chat-badge-pill {
            font-size: 11px;
            font-weight: 600;
            padding: 2px 8px;
            border-radius: 9999px;
            background: rgba(100, 116, 139, 0.12);
            color: #64748b;
            border: 1px solid rgba(100, 116, 139, 0.2);
        }
        html.dark .chat-badge-pill {
            background: rgba(148, 163, 184, 0.12);
            color: #94a3b8;
            border-color: rgba(148, 163, 184, 0.22);
        }
        .chat-badge-pill.cat {
            background: rgba(59, 130, 246, 0.12);
            color: #2563eb;
            border-color: rgba(59, 130, 246, 0.25);
        }
        html.dark .chat-badge-pill.cat {
            background: rgba(56, 189, 248, 0.14);
            color: #38bdf8;
            border-color: rgba(56, 189, 248, 0.3);
        }
        .chat-divider {
            height: 1px;
            background: var(--b3, rgba(0, 0, 0, 0.06));
            margin: 2px 0 4px;
        }
        html.dark .chat-divider {
            background: rgba(255, 255, 255, 0.08);
        }
        .chat-scroll-area {
            display: flex;
            flex-direction: column;
            gap: 12px;
            max-height: 480px;
            overflow-y: auto;
            padding: 4px 2px;
            scrollbar-width: thin;
        }
        .chat-row {
            display: flex;
            width: 100%;
        }
        .chat-row.them {
            justify-content: flex-start;
        }
        .chat-row.me {
            justify-content: flex-end;
        }
        .chat-bubble-card {
            max-width: 82%;
            padding: 10px 14px;
            border-radius: 14px;
            font-size: 13px;
            line-height: 1.5;
            word-break: break-word;
        }
        .chat-bubble-card.them {
            background-color: var(--b2, #f8fafc);
            border: 1px solid var(--b3, #e2e8f0);
            color: var(--bc, inherit);
            border-bottom-left-radius: 4px;
        }
        .chat-bubble-card.me {
            background-color: color-mix(in srgb, var(--p, #2563eb) 12%, var(--b1, #ffffff));
            border: 1px solid color-mix(in srgb, var(--p, #2563eb) 22%, transparent);
            color: var(--bc, inherit);
            border-bottom-right-radius: 4px;
        }
        html.dark .chat-bubble-card.them {
            background-color: rgba(255, 255, 255, 0.04);
            border-color: rgba(255, 255, 255, 0.08);
            color: #f1f5f9;
        }
        html.dark .chat-bubble-card.me {
            background-color: color-mix(in srgb, var(--p, #38bdf8) 18%, #0f172a);
            border-color: color-mix(in srgb, var(--p, #38bdf8) 32%, transparent);
            color: #f1f5f9;
        }
        .chat-meta-bar {
            display: flex;
            align-items: center;
            justify-content: space-between;
            gap: 10px;
            margin-bottom: 4px;
            font-size: 11px;
            font-weight: 600;
        }
        .chat-sender-them {
            color: var(--p, #2563eb);
        }
        .chat-sender-me {
            color: #16a34a;
        }
        html.dark .chat-sender-me {
            color: #4ade80;
        }
        .chat-timestamp {
            font-size: 10px;
            opacity: 0.55;
        }
        .chat-body-text {
            white-space: pre-wrap;
        }
        .chat-files-list {
            margin-top: 8px;
            display: flex;
            flex-direction: column;
            gap: 6px;
        }
        .chat-file-item {
            display: flex;
            align-items: center;
            gap: 8px;
            padding: 6px 10px;
            border-radius: 8px;
            background: rgba(0, 0, 0, 0.03);
            border: 1px solid rgba(0, 0, 0, 0.06);
            text-decoration: none;
            color: inherit;
            font-size: 11.5px;
        }
        html.dark .chat-file-item {
            background: rgba(255, 255, 255, 0.04);
            border-color: rgba(255, 255, 255, 0.08);
        }
        .chat-file-badge {
            font-size: 9.5px;
            font-weight: 700;
            padding: 2px 5px;
            border-radius: 4px;
            background: var(--p, #2563eb);
            color: var(--pc, #ffffff);
            text-transform: uppercase;
        }
        .chat-img-thumb {
            max-height: 180px;
            width: 100%;
            object-fit: cover;
            border-radius: 8px;
            display: block;
        }
        .chat-composer-box {
            display: flex;
            flex-direction: column;
            gap: 8px;
            padding-top: 10px;
            border-top: 1px solid var(--b3, rgba(0, 0, 0, 0.08));
        }
        html.dark .chat-composer-box {
            border-top-color: rgba(255, 255, 255, 0.08);
        }
        .chat-textarea {
            width: 100%;
            border-radius: 10px;
            border: 1px solid var(--b3, rgba(0, 0, 0, 0.12));
            background: var(--b1, #ffffff);
            color: var(--bc, inherit);
            padding: 8px 12px;
            font-size: 13px;
            outline: none;
            resize: vertical;
            min-height: 56px;
            line-height: 1.45;
        }
        .chat-textarea:focus {
            border-color: var(--p, #2563eb);
            box-shadow: 0 0 0 3px color-mix(in srgb, var(--p, #2563eb) 15%, transparent);
        }
        html.dark .chat-textarea {
            background: rgba(255, 255, 255, 0.04);
            border-color: rgba(255, 255, 255, 0.12);
            color: #f1f5f9;
        }
        .chat-composer-actions {
            display: flex;
            align-items: center;
            justify-content: space-between;
            gap: 10px;
        }
        .chat-attach-btn {
            display: inline-flex;
            align-items: center;
            gap: 5px;
            padding: 5px 10px;
            border-radius: 8px;
            border: 1px solid var(--b3, rgba(0, 0, 0, 0.1));
            background: var(--b2, rgba(0, 0, 0, 0.02));
            font-size: 11.5px;
            font-weight: 500;
            cursor: pointer;
            color: inherit;
        }
        html.dark .chat-attach-btn {
            border-color: rgba(255, 255, 255, 0.1);
            background: rgba(255, 255, 255, 0.04);
        }
        .chat-send-btn {
            display: inline-flex;
            align-items: center;
            gap: 5px;
            padding: 6px 14px;
            border-radius: 8px;
            background: var(--p, #2563eb);
            color: var(--pc, #ffffff);
            font-size: 12px;
            font-weight: 600;
            border: none;
            cursor: pointer;
            box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
            transition: opacity 0.15s;
        }
        .chat-send-btn:hover {
            opacity: 0.9;
        }
        .chat-closed-alert {
            padding: 10px 14px;
            border-radius: 10px;
            background: rgba(245, 158, 11, 0.08);
            border: 1px solid rgba(245, 158, 11, 0.25);
            color: #b45309;
            font-size: 12px;
            font-weight: 500;
        }
        html.dark .chat-closed-alert {
            color: #fcd34d;
        }
    </style>

    {{-- Header Ringkas Subjek & Info --}}
    <div class="chat-header-area">
        <div class="chat-subject-line">
            <h2 class="chat-subject-title">{{ $ticket->subject }}</h2>
            <div class="chat-badges-wrap">
                <span class="chat-badge-pill">{{ $ticket->ticket_number }}</span>
                <span class="chat-badge-pill cat">{{ ucfirst($ticket->category ?? 'Kendala') }}</span>
            </div>
        </div>
    </div>

    <div class="chat-divider"></div>

    {{-- Area Percakapan Pesan --}}
    <div class="chat-scroll-area" x-data x-init="$nextTick(() => { $el.scrollTop = $el.scrollHeight; })">
        @foreach ($messages as $msg)
            @php
                $isMine = ($msg->sender_type === \App\Models\Platform\User::class);
                $senderLabel = $isMine ? 'Anda (Staf Platform)' : ($msg->sender_name ?: $tenantName);
            @endphp

            <div class="chat-row {{ $isMine ? 'me' : 'them' }}">
                <div class="chat-bubble-card {{ $isMine ? 'me' : 'them' }}">
                    <div class="chat-meta-bar">
                        <span class="{{ $isMine ? 'chat-sender-me' : 'chat-sender-them' }}">{{ $senderLabel }}</span>
                        <span class="chat-timestamp">{{ $msg->created_at?->format('d M, H:i') }}</span>
                    </div>
                    <div class="chat-body-text">{{ $msg->body }}</div>

                    @if ($msg->attachments->isNotEmpty())
                        <div class="chat-files-list">
                            @foreach ($msg->attachments as $att)
                                @php
                                    $path = $att->file_path;
                                    $name = $att->file_name ?: basename((string) $path);
                                    $ext = strtoupper((string) (pathinfo($name, PATHINFO_EXTENSION) ?: 'FILE'));
                                    $url = filled($path) ? asset('storage/' . ltrim((string) $path, '/')) : null;
                                    $isImg = in_array(strtolower($ext), ['JPG', 'JPEG', 'PNG', 'WEBP', 'GIF'], true);
                                @endphp

                                @if ($isImg && filled($url))
                                    <a href="{{ $url }}" target="_blank" rel="noreferrer" style="display: block; overflow: hidden; border-radius: 8px;">
                                        <img src="{{ $url }}" alt="{{ $name }}" class="chat-img-thumb" loading="lazy" />
                                    </a>
                                @elseif (filled($url))
                                    <a href="{{ $url }}" target="_blank" rel="noreferrer" class="chat-file-item">
                                        <span class="chat-file-badge">{{ $ext }}</span>
                                        <div style="min-width: 0; flex: 1;">
                                            <div style="font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">{{ $name }}</div>
                                            <div style="font-size: 9.5px; opacity: 0.65;">Unduh Berkas</div>
                                        </div>
                                    </a>
                                @endif
                            @endforeach
                        </div>
                    @endif
                </div>
            </div>
        @endforeach
    </div>

    {{-- Form Balasan --}}
    @if ($isClosed)
        <div class="chat-closed-alert">
            🔒 Tiket ini berstatus Selesai / Ditutup. Gunakan tombol "Buka Kembali Tiket" di bagian atas jika ada tindak lanjut.
        </div>
    @else
        <div class="chat-composer-box">
            <textarea
                wire:model="replyMessage"
                class="chat-textarea"
                rows="2"
                placeholder="Ketik balasan atau solusi untuk klien yayasan..."
                x-on:keydown.enter="if (!event.shiftKey) { event.preventDefault(); $wire.send(); }"
            ></textarea>

            <div class="chat-composer-actions">
                <div style="display: flex; align-items: center; gap: 8px;">
                    @php $attId = 'att-ticket-' . $ticket->id; @endphp
                    <input id="{{ $attId }}" type="file" multiple wire:model="replyAttachments" style="display: none;" />
                    <label for="{{ $attId }}" class="chat-attach-btn">
                        📎 Lampirkan Berkas
                    </label>

                    @if (! empty($replyAttachments))
                        <span style="font-size: 11px; font-weight: 600; color: var(--p, #2563eb);">
                            {{ count($replyAttachments) }} terpilih
                        </span>
                    @endif
                </div>

                <button type="button" wire:click="send" class="chat-send-btn">
                    ➤ Kirim Balasan
                </button>
            </div>
        </div>
    @endif
</div>