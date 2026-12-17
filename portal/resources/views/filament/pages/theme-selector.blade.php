@php
    $plugin = \Nagi\FilamentDaisyUiThemes\FilamentDaisyUiThemesPlugin::get();
    $themes = $plugin->getThemes();
    $themeDataFile = base_path('vendor/osamanagi/filament-daisy-ui-themes/resources/dist/theme-data.json');
    $themeMeta = [];
    if (file_exists($themeDataFile)) {
        $json = json_decode(file_get_contents($themeDataFile), true);
        $rawThemes = $json['themes'] ?? [];
        foreach ($rawThemes as $name => $info) {
            $themeMeta[$name] = [
                'appearance' => $info['appearance'] ?? 'light',
            ];
        }
    }

    $lightCount = 0;
    $darkCount = 0;
    $themesList = [];

    foreach ($themes as $t) {
        $appearance = $themeMeta[$t]['appearance'] ?? 'light';
        if ($appearance === 'dark') {
            $darkCount++;
        } else {
            $lightCount++;
        }
        $themesList[] = [
            'name' => $t,
            'appearance' => $appearance,
        ];
    }
@endphp

<div
    x-data="{
        selectedTheme: (window.filamentDaisyThemes ? window.filamentDaisyThemes.current() : 'coffee'),
        search: '',
        filter: 'all',
        themes: {{ \Illuminate\Support\Js::from($themesList) }},
        get currentAppearance() {
            const found = this.themes.find(t => t.name === this.selectedTheme);
            return found ? found.appearance : 'light';
        },
        get visibleCount() {
            return this.themes.filter(t => this.matches(t.name, t.appearance)).length;
        },
        selectTheme(name) {
            if (window.filamentDaisyThemes) {
                window.filamentDaisyThemes.select(name);
            }
            this.selectedTheme = name;
        },
        matches(name, appearance) {
            const matchesFilter = this.filter === 'all' || this.filter === appearance;
            const matchesSearch = !this.search || name.toLowerCase().includes(this.search.toLowerCase().trim());
            return matchesFilter && matchesSearch;
        }
    }"
    x-on:filament-daisy-theme-changed.window="selectedTheme = $event.detail"
    class="edulink-theme-wrapper"
>
    <style>
        .edulink-theme-wrapper {
            display: flex;
            flex-direction: column;
            gap: 1.25rem;
            width: 100%;
            font-family: inherit;
            color: inherit;
            box-sizing: border-box;
        }

        .edulink-theme-wrapper * {
            box-sizing: border-box;
        }

        /* Hero Spotlight Banner */
        .edulink-theme-hero {
            display: flex;
            flex-wrap: wrap;
            align-items: center;
            justify-content: space-between;
            gap: 1rem;
            padding: 1.25rem 1.5rem;
            border-radius: 14px;
            background: var(--color-base-200, rgba(125, 125, 125, 0.08));
            border: 1px solid var(--color-base-300, rgba(125, 125, 125, 0.18));
            box-shadow: 0 1px 3px rgba(0, 0, 0, 0.05);
            transition: all 0.2s ease;
        }

        .edulink-theme-hero-left {
            display: flex;
            flex-direction: column;
            gap: 0.35rem;
        }

        .edulink-theme-hero-label {
            font-size: 0.75rem;
            font-weight: 600;
            letter-spacing: 0.06em;
            text-transform: uppercase;
            opacity: 0.65;
        }

        .edulink-theme-hero-title-row {
            display: flex;
            align-items: center;
            gap: 0.75rem;
            flex-wrap: wrap;
        }

        .edulink-theme-hero-title {
            font-size: 1.35rem;
            font-weight: 800;
            text-transform: capitalize;
            color: var(--color-primary, #6366f1);
            letter-spacing: -0.01em;
            line-height: 1.2;
        }

        .edulink-theme-pill {
            display: inline-flex;
            align-items: center;
            gap: 0.35rem;
            font-size: 0.725rem;
            font-weight: 600;
            padding: 0.25rem 0.65rem;
            border-radius: 9999px;
            line-height: 1;
        }

        .edulink-pill-active {
            background-color: var(--color-primary, #6366f1);
            color: var(--color-primary-content, #ffffff);
            box-shadow: 0 1px 2px rgba(0, 0, 0, 0.1);
        }

        .edulink-pill-mode {
            background-color: rgba(125, 125, 125, 0.15);
            opacity: 0.9;
        }

        /* Hero Swatch Preview Box */
        .edulink-hero-swatch-box {
            display: flex;
            align-items: center;
            gap: 0.75rem;
            padding: 0.6rem 1rem;
            border-radius: 10px;
            background: var(--color-base-100, rgba(255, 255, 255, 0.05));
            border: 1px solid var(--color-base-300, rgba(125, 125, 125, 0.18));
        }

        .edulink-hero-swatch-label {
            font-size: 0.78rem;
            font-weight: 600;
            opacity: 0.7;
        }

        .edulink-hero-swatch-mini[data-daisy-theme-swatch] {
            display: flex !important;
            align-items: center !important;
            gap: 6px !important;
            padding: 5px 8px !important;
            margin: 0 !important;
            border-radius: 7px !important;
            background-color: var(--fdut-swatch-base) !important;
            border: 1px solid rgba(0, 0, 0, 0.15) !important;
            box-shadow: inset 0 1px 2px rgba(0, 0, 0, 0.08) !important;
        }

        .edulink-hero-swatch-mini[data-daisy-theme-swatch] > * {
            inline-size: 13px !important;
            block-size: 13px !important;
            border-radius: 9999px !important;
            box-shadow: 0 1px 2px rgba(0, 0, 0, 0.25) !important;
            flex-shrink: 0 !important;
        }

        .edulink-hero-swatch-mini[data-daisy-theme-swatch] > :nth-child(1) {
            background-color: var(--fdut-swatch-content) !important;
        }
        .edulink-hero-swatch-mini[data-daisy-theme-swatch] > :nth-child(2) {
            background-color: var(--fdut-swatch-primary) !important;
        }
        .edulink-hero-swatch-mini[data-daisy-theme-swatch] > :nth-child(3) {
            background-color: var(--fdut-swatch-secondary) !important;
        }
        .edulink-hero-swatch-mini[data-daisy-theme-swatch] > :nth-child(4) {
            background-color: var(--fdut-swatch-accent) !important;
        }

        /* Filter & Search Bar */
        .edulink-theme-toolbar {
            display: flex;
            flex-direction: column;
            gap: 0.75rem;
        }

        @media (min-width: 640px) {
            .edulink-theme-toolbar {
                flex-direction: row;
                align-items: center;
                justify-content: space-between;
            }
        }

        .edulink-filter-group {
            display: inline-flex;
            align-items: center;
            background: var(--color-base-200, rgba(125, 125, 125, 0.1));
            padding: 3px;
            border-radius: 10px;
            border: 1px solid var(--color-base-300, rgba(125, 125, 125, 0.15));
            width: fit-content;
        }

        .edulink-filter-btn {
            background: transparent;
            border: none;
            cursor: pointer;
            padding: 0.4rem 0.85rem;
            font-size: 0.8rem;
            font-weight: 600;
            border-radius: 8px;
            color: inherit;
            opacity: 0.7;
            transition: all 0.15s ease;
        }

        .edulink-filter-btn:hover {
            opacity: 1;
        }

        .edulink-filter-btn.active {
            background: var(--color-base-100, #ffffff);
            color: var(--color-base-content, inherit);
            opacity: 1;
            box-shadow: 0 1px 3px rgba(0, 0, 0, 0.12);
        }

        .edulink-search-wrapper {
            position: relative;
            min-width: 240px;
        }

        .edulink-search-input {
            width: 100%;
            padding: 0.5rem 0.85rem 0.5rem 2.2rem;
            font-size: 0.85rem;
            border-radius: 9px;
            background: var(--color-base-100, #ffffff);
            color: var(--color-base-content, inherit);
            border: 1px solid var(--color-base-300, rgba(125, 125, 125, 0.25));
            outline: none;
            transition: border-color 0.15s ease, box-shadow 0.15s ease;
        }

        .edulink-search-input:focus {
            border-color: var(--color-primary, #6366f1);
            box-shadow: 0 0 0 2px color-mix(in srgb, var(--color-primary, #6366f1) 25%, transparent);
        }

        .edulink-search-icon {
            position: absolute;
            left: 0.75rem;
            top: 50%;
            transform: translateY(-50%);
            width: 14px;
            height: 14px;
            opacity: 0.5;
            pointer-events: none;
        }

        .edulink-search-clear {
            position: absolute;
            right: 0.6rem;
            top: 50%;
            transform: translateY(-50%);
            background: none;
            border: none;
            font-size: 1rem;
            cursor: pointer;
            opacity: 0.5;
            padding: 0 4px;
            color: inherit;
        }

        .edulink-search-clear:hover {
            opacity: 1;
        }

        /* Grid Cards */
        .edulink-theme-grid {
            display: grid;
            grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
            gap: 0.75rem;
            max-height: 440px;
            overflow-y: auto;
            padding: 0.25rem 0.35rem 0.5rem 0.25rem;
        }

        .edulink-theme-grid::-webkit-scrollbar {
            width: 6px;
        }

        .edulink-theme-grid::-webkit-scrollbar-track {
            background: transparent;
        }

        .edulink-theme-grid::-webkit-scrollbar-thumb {
            background: rgba(125, 125, 125, 0.25);
            border-radius: 999px;
        }

        .edulink-theme-grid::-webkit-scrollbar-thumb:hover {
            background: rgba(125, 125, 125, 0.45);
        }

        /* Card Button */
        .edulink-theme-card {
            display: flex;
            flex-direction: column;
            gap: 0.6rem;
            padding: 0.75rem;
            border-radius: 12px;
            background: var(--color-base-100, #ffffff);
            border: 1.5px solid var(--color-base-300, rgba(125, 125, 125, 0.2));
            color: var(--color-base-content, inherit);
            cursor: pointer;
            text-align: left;
            position: relative;
            transition: transform 0.15s ease, border-color 0.15s ease, box-shadow 0.15s ease;
            outline: none;
        }

        .edulink-theme-card:hover {
            transform: translateY(-2px);
            border-color: color-mix(in srgb, var(--color-primary, #6366f1) 60%, transparent);
            box-shadow: 0 4px 12px rgba(0, 0, 0, 0.08);
        }

        .edulink-theme-card.is-active {
            border-color: var(--color-primary, #6366f1) !important;
            box-shadow: 0 0 0 2px var(--color-primary, #6366f1), 0 4px 14px color-mix(in srgb, var(--color-primary, #6366f1) 25%, transparent) !important;
            background: color-mix(in srgb, var(--color-primary, #6366f1) 7%, var(--color-base-100, #ffffff));
        }

        /* Swatch Palette Preview inside Card */
        .edulink-card-swatch[data-daisy-theme-swatch] {
            width: 100% !important;
            height: 32px !important;
            border-radius: 8px !important;
            background-color: var(--fdut-swatch-base) !important;
            border: 1px solid rgba(0, 0, 0, 0.12) !important;
            display: flex !important;
            align-items: center !important;
            justify-content: space-around !important;
            padding: 0 10px !important;
            margin: 0 !important;
            box-shadow: inset 0 1px 2px rgba(0, 0, 0, 0.06) !important;
        }

        .edulink-card-swatch[data-daisy-theme-swatch] > * {
            inline-size: 13px !important;
            block-size: 13px !important;
            border-radius: 9999px !important;
            box-shadow: 0 1px 2px rgba(0, 0, 0, 0.25) !important;
            flex-shrink: 0 !important;
        }

        .edulink-card-swatch[data-daisy-theme-swatch] > :nth-child(1) {
            background-color: var(--fdut-swatch-content) !important;
        }
        .edulink-card-swatch[data-daisy-theme-swatch] > :nth-child(2) {
            background-color: var(--fdut-swatch-primary) !important;
        }
        .edulink-card-swatch[data-daisy-theme-swatch] > :nth-child(3) {
            background-color: var(--fdut-swatch-secondary) !important;
        }
        .edulink-card-swatch[data-daisy-theme-swatch] > :nth-child(4) {
            background-color: var(--fdut-swatch-accent) !important;
        }

        /* Card Meta */
        .edulink-card-header {
            display: flex;
            align-items: center;
            justify-content: space-between;
            gap: 0.35rem;
            width: 100%;
        }

        .edulink-card-name {
            font-size: 0.85rem;
            font-weight: 700;
            text-transform: capitalize;
            white-space: nowrap;
            overflow: hidden;
            text-overflow: ellipsis;
            line-height: 1.2;
        }

        .edulink-card-badge {
            font-size: 0.675rem;
            font-weight: 700;
            padding: 0.15rem 0.45rem;
            border-radius: 6px;
            background-color: var(--color-primary, #6366f1);
            color: var(--color-primary-content, #ffffff);
            line-height: 1.1;
            flex-shrink: 0;
        }

        .edulink-card-footer {
            display: flex;
            align-items: center;
            justify-content: space-between;
            font-size: 0.72rem;
            opacity: 0.65;
            font-weight: 500;
        }

        .edulink-empty-state {
            grid-column: 1 / -1;
            text-align: center;
            padding: 2.5rem 1rem;
            opacity: 0.6;
            font-size: 0.875rem;
        }
    </style>

    {{-- Active Theme Hero Spotlight --}}
    <div class="edulink-theme-hero">
        <div class="edulink-theme-hero-left">
            <span class="edulink-theme-hero-label">Tema Aktif Panel</span>
            <div class="edulink-theme-hero-title-row">
                <span class="edulink-theme-hero-title" x-text="selectedTheme"></span>
                <span class="edulink-theme-pill edulink-pill-active">
                    <svg style="width: 12px; height: 12px;" fill="none" stroke="currentColor" stroke-width="2.5" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" d="M4.5 12.75l6 6 9-13.5"></path>
                    </svg>
                    Aktif
                </span>
                <span class="edulink-theme-pill edulink-pill-mode" x-text="currentAppearance === 'dark' ? '🌙 Mode Gelap' : '☀️ Mode Terang'"></span>
            </div>
        </div>

        <div class="edulink-hero-swatch-box">
            <span class="edulink-hero-swatch-label">Palet Aktif:</span>
            <div class="edulink-hero-swatch-mini" :data-daisy-theme-swatch="selectedTheme">
                <span></span>
                <span></span>
                <span></span>
                <span></span>
            </div>
        </div>
    </div>

    {{-- Toolbar (Filter Tabs + Search) --}}
    <div class="edulink-theme-toolbar">
        <div class="edulink-filter-group">
            <button
                type="button"
                class="edulink-filter-btn"
                :class="{ 'active': filter === 'all' }"
                x-on:click="filter = 'all'"
            >
                Semua ({{ count($themes) }})
            </button>
            <button
                type="button"
                class="edulink-filter-btn"
                :class="{ 'active': filter === 'light' }"
                x-on:click="filter = 'light'"
            >
                ☀️ Terang ({{ $lightCount }})
            </button>
            <button
                type="button"
                class="edulink-filter-btn"
                :class="{ 'active': filter === 'dark' }"
                x-on:click="filter = 'dark'"
            >
                🌙 Gelap ({{ $darkCount }})
            </button>
        </div>

        <div class="edulink-search-wrapper">
            <svg class="edulink-search-icon" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M21 21l-5.197-5.197m0 0A7.5 7.5 0 105.196 5.196a7.5 7.5 0 0010.607 10.607z"></path>
            </svg>
            <input
                type="text"
                x-model="search"
                placeholder="Cari tema..."
                class="edulink-search-input"
            />
            <button
                type="button"
                class="edulink-search-clear"
                x-show="search.length > 0"
                x-on:click="search = ''"
                aria-label="Bersihkan pencarian"
            >
                &times;
            </button>
        </div>
    </div>

    {{-- Themes Grid --}}
    <div class="edulink-theme-grid">
        @foreach ($themesList as $t)
            @php
                $themeName = $t['name'];
                $themeApp = $t['appearance'];
            @endphp
            <button
                type="button"
                x-show="matches('{{ $themeName }}', '{{ $themeApp }}')"
                x-on:click="selectTheme('{{ $themeName }}')"
                :class="{ 'is-active': selectedTheme === '{{ $themeName }}' }"
                class="edulink-theme-card"
            >
                {{-- Swatch Preview Box --}}
                <div class="edulink-card-swatch" data-daisy-theme-swatch="{{ $themeName }}">
                    <span></span>
                    <span></span>
                    <span></span>
                    <span></span>
                </div>

                {{-- Name & Status --}}
                <div class="edulink-card-header">
                    <span class="edulink-card-name">{{ $themeName }}</span>
                    <span
                        x-show="selectedTheme === '{{ $themeName }}'"
                        class="edulink-card-badge"
                    >
                        ✓
                    </span>
                </div>

                <div class="edulink-card-footer">
                    <span>{{ $themeApp === 'dark' ? '🌙 Gelap' : '☀️ Terang' }}</span>
                    <span style="font-size: 0.7rem; font-weight: 600; color: var(--color-primary, #6366f1);" x-show="selectedTheme === '{{ $themeName }}'">Dipakai</span>
                </div>
            </button>
        @endforeach

        <div class="edulink-empty-state" x-show="visibleCount === 0" style="display: none;">
            Tidak ada tema yang cocok dengan kata kunci atau filter pencarian.
        </div>
    </div>
</div>
