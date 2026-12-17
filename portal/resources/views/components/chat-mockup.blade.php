@props([
    'title',
    'subtitle' => null,
    'avatarUrl' => null,
    'avatarText' => 'H',
    'statusText' => 'Online',
])

<style>
    .cmk-layout { display: grid; grid-template-columns: 1fr; gap: 24px; align-items: start; }
    @media (min-width: 1280px) { .cmk-layout.has-aside { grid-template-columns: 380px 1fr; } }

    .cmk-shell { display: flex; justify-content: center; width: 100%; }
    @media (min-width: 1280px) { .cmk-layout.has-aside .cmk-shell { justify-content: flex-start; } }
    .cmk-phone { width: 100%; max-width: 580px; }
    .cmk-frame { padding: 12px; border-radius: 32px; background: linear-gradient(180deg, #f3f4f6 0%, #fff 100%); box-shadow: 0 20px 45px rgba(0, 0, 0, .08); }
    .cmk-device { border-radius: 26px; overflow: hidden; border: 1px solid rgba(0, 0, 0, .08); background: #fff; }
    .cmk-topbar { padding: 18px 20px 14px; background: #fff; border-bottom: 1px solid rgba(0, 0, 0, .06); }
    .cmk-notch { width: 140px; height: 18px; border-radius: 999px; background: #f3f4f6; margin: 0 auto; }
    .cmk-header { margin-top: 14px; display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
    .cmk-title { display: flex; gap: 12px; align-items: center; min-width: 0; }
    .cmk-avatar { position: relative; width: 44px; height: 44px; border-radius: 999px; background: #2563eb; color: #fff; display: flex; align-items: center; justify-content: center; font-weight: 800; overflow: hidden; flex: none; font-size: 16px; }
    .cmk-avatar img { width: 100%; height: 100%; object-fit: cover; }
    .cmk-dot { position: absolute; right: 0; bottom: 0; width: 11px; height: 11px; border-radius: 999px; background: #10b981; border: 2px solid #fff; }
    .cmk-title h3 { margin: 0; font-size: 15px; font-weight: 700; line-height: 1.2; color: rgba(15, 23, 42, 1); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .cmk-title p { margin: 3px 0 0; font-size: 12px; color: #10b981; font-weight: 600; }
    .cmk-sub { margin-top: 10px; display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
    .cmk-badge { display: inline-flex; align-items: center; padding: 4px 10px; border-radius: 999px; font-size: 11px; font-weight: 700; border: 1px solid rgba(107, 114, 128, 0.2); background: rgba(107, 114, 128, 0.08); color: rgba(15, 23, 42, 0.85); }

    .cmk-chat { height: 55vh; min-height: 380px; overflow-y: auto; padding: 18px; background: linear-gradient(180deg, #f8fafc 0%, #f1f5f9 100%); scrollbar-width: thin; scrollbar-color: rgba(15, 23, 42, .2) transparent; }
    .cmk-chat::-webkit-scrollbar { width: 6px; }
    .cmk-chat::-webkit-scrollbar-thumb { background: rgba(15, 23, 42, .18); border-radius: 999px; }

    .cmk-thread { display: flex; flex-direction: column; gap: 12px; }
    .cmk-line { display: flex; }
    .cmk-line--me { justify-content: flex-end; }
    .cmk-line--them { justify-content: flex-start; }
    .cmk-bubble { max-width: min(480px, 86%); border-radius: 18px; padding: 10px 14px; border: 1px solid rgba(107, 114, 128, 0.12); box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04); }
    .cmk-bubble--me { background: #dcfce7; border-color: #bbf7d0; color: #14532d; }
    .cmk-bubble--them { background: #ffffff; border-color: rgba(0, 0, 0, 0.08); color: #0f172a; }
    .cmk-text { line-height: 1.55; white-space: pre-wrap; font-size: 13.5px; word-break: break-word; }
    .cmk-files { margin-top: 10px; display: flex; flex-direction: column; gap: 8px; }
    .cmk-file { display: flex; align-items: center; gap: 10px; border-radius: 12px; padding: 8px 12px; border: 1px solid rgba(107, 114, 128, 0.16); background: rgba(107, 114, 128, 0.06); text-decoration: none; color: inherit; }
    .cmk-file:hover { background: rgba(107, 114, 128, 0.12); }
    .cmk-image { display: block; border-radius: 12px; overflow: hidden; border: 1px solid rgba(107, 114, 128, 0.16); text-decoration: none; }
    .cmk-img { width: 100%; height: auto; display: block; max-height: 240px; object-fit: cover; }
    .cmk-file-icon { width: 32px; height: 32px; border-radius: 8px; display: flex; align-items: center; justify-content: center; font-weight: 700; font-size: 10px; background: rgba(37, 99, 235, 0.12); color: #1d4ed8; border: 1px solid rgba(37, 99, 235, 0.2); flex: none; }
    .cmk-file-name { font-weight: 600; font-size: 12px; line-height: 1.2; display: block; }
    .cmk-file-sub { font-size: 10px; color: rgba(15, 23, 42, .5); display: block; }
    .cmk-meta { margin-top: 6px; display: flex; gap: 8px; justify-content: flex-end; align-items: center; font-size: 10px; font-weight: 700; text-transform: uppercase; opacity: 0.65; }

    .cmk-composer { padding: 12px 16px; background: #fff; border-top: 1px solid rgba(0, 0, 0, .06); }
    .cmk-home { margin: 10px auto 0; width: 80px; height: 5px; border-radius: 999px; background: rgba(0, 0, 0, .14); }

    .cmk-compose-row { display: flex; align-items: center; gap: 8px; }
    .cmk-input { flex: 1; border: 1px solid rgba(0, 0, 0, .14); border-radius: 20px; padding: 9px 14px; font-size: 13px; outline: none; background: #fff; resize: none; line-height: 1.4; min-height: 38px; max-height: 120px; }
    .cmk-input:focus { border-color: rgba(37, 99, 235, .6); box-shadow: 0 0 0 3px rgba(37, 99, 235, .1); }
    .cmk-file-input { display: none; }
    .cmk-icon-btn { width: 38px; height: 38px; border-radius: 999px; display: inline-flex; align-items: center; justify-content: center; border: 1px solid rgba(0, 0, 0, .12); background: rgba(15, 23, 42, 0.04); cursor: pointer; flex: none; color: #475569; }
    .cmk-icon-btn:hover { background: rgba(15, 23, 42, 0.08); }
    .cmk-send-btn { width: 38px; height: 38px; border-radius: 999px; display: inline-flex; align-items: center; justify-content: center; border: 1px solid rgba(37, 99, 235, 0.2); background: #2563eb; color: #ffffff; cursor: pointer; flex: none; transition: background 0.15s; }
    .cmk-send-btn:hover { background: #1d4ed8; }
    .cmk-ico { width: 17px; height: 17px; }
    .cmk-upload-hint { margin-top: 8px; font-size: 11px; font-weight: 600; color: #2563eb; }

    .cmk-closed { border-radius: 14px; background: #fef2f2; border: 1px solid #fecaca; padding: 12px 14px; font-size: 13px; font-weight: 700; color: #991b1b; }
    .cmk-closed-sub { margin-top: 4px; font-size: 12px; font-weight: 500; color: #b91c1c; }

    .cmk-aside { display: flex; flex-direction: column; gap: 16px; }
    .cmk-card { border: 1px solid rgba(0, 0, 0, .08); border-radius: 16px; background: #fff; padding: 18px; box-shadow: 0 2px 8px rgba(0, 0, 0, .04); }
    .cmk-card h4 { margin: 0; font-size: 14px; font-weight: 700; color: rgba(15, 23, 42, 1); }
    .cmk-kv { margin-top: 14px; display: grid; grid-template-columns: 1fr; gap: 12px; }
    .cmk-k { font-size: 11px; font-weight: 700; letter-spacing: 0.05em; text-transform: uppercase; color: rgba(15, 23, 42, .5); }
    .cmk-v { margin-top: 2px; font-size: 13px; font-weight: 600; color: rgba(15, 23, 42, 1); }

    /* Dark Mode */
    html.dark .cmk-frame { background: linear-gradient(180deg, #1e293b 0%, #0f172a 100%); box-shadow: 0 20px 45px rgba(0, 0, 0, .4); }
    html.dark .cmk-device { border-color: rgba(255, 255, 255, .1); background: #0f172a; }
    html.dark .cmk-topbar { background: #0f172a; border-bottom-color: rgba(255, 255, 255, .08); }
    html.dark .cmk-notch { background: #1e293b; }
    html.dark .cmk-title h3 { color: #f1f5f9; }
    html.dark .cmk-badge { border-color: rgba(255, 255, 255, .12); background: rgba(255, 255, 255, .06); color: #cbd5e1; }
    html.dark .cmk-chat { background: linear-gradient(180deg, #0f172a 0%, #090d16 100%); }
    html.dark .cmk-chat::-webkit-scrollbar-thumb { background: rgba(255, 255, 255, .2); }
    html.dark .cmk-bubble--them { background: #1e293b; border-color: rgba(255, 255, 255, .08); color: #f1f5f9; }
    html.dark .cmk-bubble--me { background: rgba(16, 185, 129, .18); border-color: rgba(16, 185, 129, .3); color: #a7f3d0; }
    html.dark .cmk-composer { background: #0f172a; border-top-color: rgba(255, 255, 255, .08); }
    html.dark .cmk-home { background: rgba(255, 255, 255, .16); }
    html.dark .cmk-input { background: #1e293b; color: #f1f5f9; border-color: rgba(255, 255, 255, .12); }
    html.dark .cmk-icon-btn { border-color: rgba(255, 255, 255, .12); background: rgba(255, 255, 255, .06); color: #94a3b8; }
    html.dark .cmk-card { background: #0f172a; border-color: rgba(255, 255, 255, .08); }
    html.dark .cmk-card h4 { color: #f1f5f9; }
    html.dark .cmk-k { color: #94a3b8; }
    html.dark .cmk-v { color: #f1f5f9; }
    html.dark .cmk-closed { background: rgba(239, 68, 68, 0.15); border-color: rgba(239, 68, 68, 0.3); color: #fca5a5; }
    html.dark .cmk-closed-sub { color: #f87171; }
</style>

<div {{ $attributes->merge(['class' => 'cmk-layout '.(isset($aside) ? 'has-aside' : '')]) }}>
    @if (isset($aside))
        <div class="cmk-aside">
            {{ $aside }}
        </div>
    @endif

    <div class="cmk-shell">
        <div class="cmk-phone">
            <div class="cmk-frame">
                <div class="cmk-device">
                    <div class="cmk-topbar">
                        <div class="cmk-notch"></div>
                        <div class="cmk-header">
                            <div class="cmk-title">
                                <div class="cmk-avatar">
                                    @if (filled($avatarUrl))
                                        <img src="{{ $avatarUrl }}" alt="Avatar" />
                                    @else
                                        {{ $avatarText }}
                                    @endif
                                    <span class="cmk-dot"></span>
                                </div>
                                <div style="min-width:0;">
                                    <h3>{{ $title }}</h3>
                                    <p>{{ $statusText }}</p>
                                </div>
                            </div>
                            <div>
                                {{ $actions ?? '' }}
                            </div>
                        </div>

                        @if (trim((string) ($subtitle ?? '')) !== '' || isset($badges))
                            <div class="cmk-sub">
                                @if (trim((string) ($subtitle ?? '')) !== '')
                                    <span class="cmk-badge">{{ $subtitle }}</span>
                                @endif

                                {{ $badges ?? '' }}
                            </div>
                        @endif
                    </div>

                    <div class="cmk-chat">
                        {{ $slot }}
                    </div>

                    <div class="cmk-composer">
                        {{ $composer ?? '' }}
                    </div>
                </div>

                <div class="cmk-home"></div>
            </div>
        </div>
    </div>
</div>
