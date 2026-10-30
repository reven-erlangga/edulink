<!--
  ORGANISM · CommandPalette (Search Modal ala Laravel Docs / Algolia DocSearch)
  Modal dialog pencarian global cepat dengan shortcut ⌘K / Ctrl+K, pengelompokan
  kategori, navigasi keyboard lengkap, dan riwayat / aksi cepat.
-->
<script lang="ts">
  import MagnifyingGlass from 'svelte-heros-v2/MagnifyingGlass.svelte';
  import XMark from 'svelte-heros-v2/XMark.svelte';
  import ArrowRight from 'svelte-heros-v2/ArrowRight.svelte';
  import AcademicCap from 'svelte-heros-v2/AcademicCap.svelte';
  import BookOpen from 'svelte-heros-v2/BookOpen.svelte';
  import CalendarDays from 'svelte-heros-v2/CalendarDays.svelte';
  import UserGroup from 'svelte-heros-v2/UserGroup.svelte';
  import Users from 'svelte-heros-v2/Users.svelte';
  import DocumentText from 'svelte-heros-v2/DocumentText.svelte';
  import Banknotes from 'svelte-heros-v2/Banknotes.svelte';
  import Sparkles from 'svelte-heros-v2/Sparkles.svelte';
  import Cog6Tooth from 'svelte-heros-v2/Cog6Tooth.svelte';
  import ClipboardDocumentCheck from 'svelte-heros-v2/ClipboardDocumentCheck.svelte';
  import ArrowUturnLeft from 'svelte-heros-v2/ArrowUturnLeft.svelte';

  import type { CommandPaletteProps, CommandPaletteItem } from './command-palette.types';

  let {
    open = $bindable(false),
    placeholder = 'Cari dokumentasi, modul, kelas, siswa, guru…',
    items: customItems,
    onclose,
    onselect,
    class: className = '',
  }: CommandPaletteProps = $props();

  let dialogEl = $state<HTMLDialogElement | null>(null);
  let inputEl = $state<HTMLInputElement | null>(null);
  let query = $state('');
  let selectedIndex = $state(0);
  let isClosing = $state(false);
  let itemElements: Record<number, HTMLElement | null> = {};

  const DEFAULT_ITEMS: CommandPaletteItem[] = [
    // ── Halaman & Menu Utama ───────────────────────────
    {
      id: 'nav-dashboard',
      title: 'Dashboard',
      subtitle: 'Ringkasan analitik, statistik siswa & kehadiran',
      category: 'Menu & Halaman',
      href: '/',
      icon: 'dashboard',
      keywords: ['beranda', 'home', 'statistik', 'overview', 'ringkasan'],
    },
    {
      id: 'nav-students',
      title: 'Data Siswa (Students)',
      subtitle: 'Daftar induk siswa, NISN, status aktif & biodata',
      category: 'Menu & Halaman',
      href: '/students',
      icon: 'students',
      keywords: ['murid', 'anak', 'nis', 'nisn', 'peserta didik', 'rombel'],
    },
    {
      id: 'nav-teachers',
      title: 'Data Guru & Staf (Teachers)',
      subtitle: 'Direktori pendidik, NIP, mapel ampu & status kepegawaian',
      category: 'Menu & Halaman',
      href: '/teachers',
      icon: 'teachers',
      keywords: ['pengajar', 'ustadz', 'ustadzah', 'nip', 'staf', 'guru'],
    },
    {
      id: 'nav-classes',
      title: 'Data Kelas (Classes)',
      subtitle: 'Manajemen rombel, tingkat, jurusan & wali kelas',
      category: 'Menu & Halaman',
      href: '/classes',
      icon: 'classes',
      keywords: ['rombel', 'tingkat', 'jurusan', 'wali kelas', 'ruang'],
    },
    {
      id: 'nav-attendance',
      title: 'Presensi & Absensi (Attendance)',
      subtitle: 'Catat kehadiran harian, per mapel & rekapitulasi izin/sakit',
      category: 'Menu & Halaman',
      href: '/attendance',
      icon: 'attendance',
      keywords: ['absen', 'hadir', 'izin', 'sakit', 'alpa', 'rekap absensi'],
    },
    {
      id: 'nav-schedule',
      title: 'Jadwal Pelajaran (Schedule)',
      subtitle: 'Jadwal belajar-mengajar mingguan & deteksi bentrok ruang',
      category: 'Menu & Halaman',
      href: '/schedule',
      icon: 'schedule',
      keywords: ['roster', 'waktu', 'jam pelajaran', 'kalender', 'jadwal'],
    },
    {
      id: 'nav-grades',
      title: 'Penilaian & Rapor (Grades)',
      subtitle: 'Input nilai formatif, sumatif, PTS, PAS & cetak rapor',
      category: 'Menu & Halaman',
      href: '/grades',
      icon: 'grades',
      keywords: ['nilai', 'rapor', 'kkm', 'pts', 'pas', 'ujian', 'evaluasi'],
    },

    // ── Modul Pembelajaran & Akademik ─────────────────
    {
      id: 'acad-materials',
      title: 'Modul Pembelajaran & Bahan Ajar',
      subtitle: 'Materi pelajaran, dokumen modul ajar, slide & video pembelajaran',
      category: 'Modul Pembelajaran',
      href: '/subjects',
      icon: 'book',
      badge: 'Akademik',
      keywords: ['materi', 'modul ajar', 'bahan ajar', 'buku', 'pertemuan', 'slide', 'download'],
    },
    {
      id: 'acad-curriculum',
      title: 'Kurikulum & Capaian Belajar',
      subtitle: 'Struktur Kurikulum Merdeka (CP/ATP) dan K13 per tingkat',
      category: 'Modul Pembelajaran',
      href: '/subjects/curriculum',
      icon: 'book',
      badge: 'Merdeka',
      keywords: ['kurikulum', 'merdeka', 'k13', 'cp', 'atp', 'silabus', 'rpp', 'capaian'],
    },
    {
      id: 'acad-subjects',
      title: 'Mata Pelajaran & Pengampu',
      subtitle: 'Daftar mata pelajaran, alokasi jam mingguan & SK mengajar',
      category: 'Modul Pembelajaran',
      href: '/subjects',
      icon: 'book',
      keywords: ['mapel', 'mata pelajaran', 'guru ampu', 'beban ajar', 'kredit'],
    },
    {
      id: 'acad-admissions',
      title: 'PPDB (Penerimaan Siswa Baru)',
      subtitle: 'Pendaftaran peserta didik baru, seleksi & berkas masuk',
      category: 'Modul Pembelajaran',
      href: '/admissions',
      icon: 'academic',
      keywords: ['ppdb', 'daftar baru', 'calon siswa', 'registrasi', 'seleksi'],
    },

    // ── Keuangan & Tagihan ─────────────────────────────
    {
      id: 'fin-invoices',
      title: 'Tagihan & SPP (Invoices)',
      subtitle: 'Generate tagihan massal, status lunas & tunggakan',
      category: 'Keuangan',
      href: '/invoices',
      icon: 'finance',
      keywords: ['spp', 'tagihan', 'iuran', 'biaya', 'uang gedung', 'invoice'],
    },
    {
      id: 'fin-payments',
      title: 'Pencatatan Pembayaran',
      subtitle: 'Verifikasi kasir tata usaha, kwitansi & mutasi bayar',
      category: 'Keuangan',
      href: '/payments',
      icon: 'finance',
      keywords: ['bayar', 'kwitansi', 'kasir', 'transfer', 'lunas', 'struk'],
    },
    {
      id: 'fin-arrears',
      title: 'Daftar Tunggakan Biaya',
      subtitle: 'Monitoring siswa dengan tunggakan SPP & pengingat wali',
      category: 'Keuangan',
      href: '/reports/arrears',
      icon: 'finance',
      keywords: ['tunggakan', 'belum bayar', 'arrier', 'peringatan', 'spp telat'],
    },

    // ── Aksi Cepat (Quick Actions) ─────────────────────
    {
      id: 'act-add-student',
      title: 'Tambah Siswa Baru',
      subtitle: 'Input data pendaftaran murid baru ke dalam sistem',
      category: 'Aksi Cepat',
      href: '/students/new',
      icon: 'action',
      badge: 'Action',
      keywords: ['tambah siswa', 'siswa baru', 'input siswa', 'daftar murid'],
    },
    {
      id: 'act-add-teacher',
      title: 'Tambah Guru / Pendidik',
      subtitle: 'Buat akun pengajar baru dan tentukan hak akses',
      category: 'Aksi Cepat',
      href: '/teachers/new',
      icon: 'action',
      badge: 'Action',
      keywords: ['tambah guru', 'guru baru', 'buat akun guru', 'input ustadz'],
    },
    {
      id: 'act-input-attendance',
      title: 'Input Absensi Hari Ini',
      subtitle: 'Buka lembar presensi cepat kelas sekarang',
      category: 'Aksi Cepat',
      href: '/attendance',
      icon: 'action',
      badge: 'Presensi',
      keywords: ['absen sekarang', 'catat kehadiran', 'presensi hari ini'],
    },
    {
      id: 'act-input-grades',
      title: 'Input Nilai Ulangan / Formatif',
      subtitle: 'Entri massal nilai siswa per mata pelajaran',
      category: 'Aksi Cepat',
      href: '/grades',
      icon: 'action',
      badge: 'Nilai',
      keywords: ['input nilai', 'nilai tugas', 'isi nilai', 'ulangan'],
    },

    // ── Pengaturan & Sistem ───────────────────────────
    {
      id: 'sys-profile',
      title: 'Profil Sekolah & Akun',
      subtitle: 'Pengaturan nama sekolah, logo, kop surat & identitas akun',
      category: 'Pengaturan',
      href: '/settings/profile',
      icon: 'settings',
      keywords: ['profil', 'identitas', 'logo sekolah', 'kop', 'nama yayasan'],
    },
    {
      id: 'sys-settings',
      title: 'Pengaturan Sistem & Hak Akses',
      subtitle: 'Role permission, konfigurasi semester aktif & integrasi',
      category: 'Pengaturan',
      href: '/settings',
      icon: 'settings',
      keywords: ['konfigurasi', 'pengaturan', 'role', 'akses', 'permission', 'sistem'],
    },
  ];

  const allItems = $derived(customItems && customItems.length > 0 ? customItems : DEFAULT_ITEMS);

  // Filter items sesuai kata kunci
  const filteredFlatItems = $derived.by(() => {
    const q = query.trim().toLowerCase();
    if (!q) {
      // Saat kosong, tampilkan item-item populer / rekomendasi
      return allItems.slice(0, 10);
    }

    return allItems.filter((item) => {
      const matchTitle = item.title.toLowerCase().includes(q);
      const matchSubtitle = item.subtitle?.toLowerCase().includes(q) ?? false;
      const matchCategory = item.category.toLowerCase().includes(q);
      const matchHref = item.href?.toLowerCase().includes(q) ?? false;
      const matchKeywords = item.keywords?.some((k) => k.toLowerCase().includes(q)) ?? false;
      return matchTitle || matchSubtitle || matchCategory || matchHref || matchKeywords;
    });
  });

  // Kelompokkan per kategori untuk tampilan terstruktur ala Algolia DocSearch
  const groupedResults = $derived.by(() => {
    const groups: { category: string; items: { item: CommandPaletteItem; flatIndex: number }[] }[] = [];
    const groupMap = new Map<string, { item: CommandPaletteItem; flatIndex: number }[]>();

    filteredFlatItems.forEach((item, flatIndex) => {
      if (!groupMap.has(item.category)) {
        groupMap.set(item.category, []);
      }
      groupMap.get(item.category)!.push({ item, flatIndex });
    });

    for (const [category, items] of groupMap.entries()) {
      groups.push({ category, items });
    }

    return groups;
  });

  // Sinkronisasi status open dengan elemen HTML5 <dialog>
  $effect(() => {
    if (!dialogEl) return;
    if (open && !dialogEl.open) {
      dialogEl.showModal();
      dialogEl.classList.remove('modal-animating-out');
      dialogEl.classList.add('modal-animating-in');
      selectedIndex = 0;
      setTimeout(() => {
        inputEl?.focus();
        inputEl?.select();
      }, 50);
      const timer = setTimeout(() => {
        dialogEl?.classList.remove('modal-animating-in');
      }, 210);
      return () => clearTimeout(timer);
    } else if (!open && dialogEl.open && !isClosing) {
      closeWithAnimation();
    }
  });

  // Global Keyboard Listener untuk ⌘K / Ctrl+K
  $effect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        if (open) {
          closeWithAnimation();
        } else {
          open = true;
        }
      }
    }

    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  });

  function closeWithAnimation() {
    if (!dialogEl || isClosing) return;
    isClosing = true;
    dialogEl.classList.remove('modal-animating-in');
    dialogEl.classList.add('modal-animating-out');

    setTimeout(() => {
      dialogEl?.classList.remove('modal-animating-out');
      if (dialogEl?.open) {
        dialogEl.close();
      }
      open = false;
      isClosing = false;
      query = '';
      onclose?.();
    }, 170);
  }

  function handleCancel(e: Event) {
    e.preventDefault();
    closeWithAnimation();
  }

  function handleBackdropClick(e: MouseEvent) {
    if (!dialogEl || isClosing) return;
    if (e.target === dialogEl) {
      const rect = dialogEl.getBoundingClientRect();
      const isInside =
        rect.top <= e.clientY &&
        e.clientY <= rect.top + rect.height &&
        rect.left <= e.clientX &&
        e.clientX <= rect.left + rect.width;
      if (!isInside) {
        closeWithAnimation();
      }
    }
  }

  function handleInputKeyDown(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (filteredFlatItems.length === 0) return;
      selectedIndex = (selectedIndex + 1) % filteredFlatItems.length;
      scrollToSelected();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (filteredFlatItems.length === 0) return;
      selectedIndex = (selectedIndex - 1 + filteredFlatItems.length) % filteredFlatItems.length;
      scrollToSelected();
    } else if (e.key === 'Enter') {
      e.preventDefault();
      const current = filteredFlatItems[selectedIndex];
      if (current) {
        selectItem(current);
      }
    } else if (e.key === 'Escape') {
      e.preventDefault();
      closeWithAnimation();
    }
  }

  function scrollToSelected() {
    const el = itemElements[selectedIndex];
    if (el) {
      el.scrollIntoView({ block: 'nearest' });
    }
  }

  function selectItem(item: CommandPaletteItem) {
    onselect?.(item);
    if (item.action) {
      item.action();
    } else if (item.href) {
      window.location.href = item.href;
    }
    closeWithAnimation();
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<dialog
  bind:this={dialogEl}
  oncancel={handleCancel}
  onclick={handleBackdropClick}
  aria-label="Pencarian Global"
  class={[
    'fixed top-[8vh] left-1/2 -translate-x-1/2 m-0 w-[calc(100%-2rem)] max-w-2xl',
    'rounded-2xl border border-neutral-200 bg-neutral-0 text-neutral-900',
    'p-0 shadow-2xl outline-hidden overflow-hidden',
    'backdrop:bg-black/45 dark:backdrop:bg-black/75 backdrop:backdrop-blur-xs dark:backdrop:backdrop-blur-sm',
    className,
  ]}
>
  <div class="flex flex-col max-h-[80vh]">
    <!-- ── Search Header (Input Bar) ───────────────────────── -->
    <div class="relative flex items-center border-b border-neutral-200 px-4 py-3.5 sm:px-5">
      <div class="text-brand-600 mr-3 shrink-0">
        <MagnifyingGlass class="size-5" />
      </div>

      <input
        bind:this={inputEl}
        bind:value={query}
        onkeydown={handleInputKeyDown}
        type="search"
        {placeholder}
        autocomplete="off"
        spellcheck="false"
        class="w-full bg-transparent text-sm sm:text-base font-medium text-neutral-900 placeholder:text-neutral-400 focus:outline-hidden"
      />

      <div class="flex items-center gap-1.5 shrink-0 ml-2">
        {#if query}
          <button
            type="button"
            onclick={() => {
              query = '';
              inputEl?.focus();
            }}
            aria-label="Bersihkan pencarian"
            class="flex size-6 items-center justify-center rounded-md text-neutral-400 hover:bg-neutral-100 hover:text-neutral-600 transition-colors cursor-pointer"
          >
            <XMark class="size-4" />
          </button>
        {/if}

        <button
          type="button"
          onclick={closeWithAnimation}
          aria-label="Tutup pencarian (ESC)"
          class="hidden sm:inline-flex items-center rounded-md border border-neutral-200 bg-neutral-100 px-2 py-0.5 text-3xs font-semibold text-neutral-500 hover:border-neutral-300 transition-colors cursor-pointer"
        >
          ESC
        </button>
      </div>
    </div>

    <!-- ── Search Results List ────────────────────────────── -->
    <div class="flex-1 overflow-y-auto p-2 sm:p-3 divide-y divide-neutral-100">
      {#if filteredFlatItems.length === 0}
        <!-- State: Hasil Tidak Ditemukan -->
        <div class="flex flex-col items-center justify-center px-6 py-12 text-center">
          <div class="flex size-12 items-center justify-center rounded-full bg-neutral-100 text-neutral-400 mb-3">
            <MagnifyingGlass class="size-6" />
          </div>
          <p class="text-sm font-semibold text-neutral-800">
            Tidak ada hasil untuk "{query}"
          </p>
          <p class="mt-1 text-xs text-neutral-500 max-w-sm">
            Coba cari dengan kata kunci lain seperti: <span class="font-medium text-neutral-700">siswa, guru, materi, jadwal, spp, atau nilai</span>.
          </p>
        </div>
      {:else}
        {#each groupedResults as group (group.category)}
          <div class="py-2 first:pt-1 last:pb-1">
            <!-- Category Header -->
            <div class="flex items-center justify-between px-3 py-1.5 text-3xs font-bold tracking-wider uppercase text-neutral-400">
              <span>{group.category}</span>
              <span class="text-neutral-400 font-normal">({group.items.length})</span>
            </div>

            <!-- Category Items -->
            <div class="mt-1 space-y-1">
              {#each group.items as { item, flatIndex } (item.id)}
                {@const isSelected = selectedIndex === flatIndex}
                <button
                  type="button"
                  bind:this={itemElements[flatIndex]}
                  onclick={() => selectItem(item)}
                  onmouseenter={() => (selectedIndex = flatIndex)}
                  class={[
                    'group relative flex w-full items-center justify-between rounded-xl px-3 py-2.5 text-left transition-all cursor-pointer',
                    isSelected
                      ? 'bg-brand-50/80 text-brand-900 dark:bg-brand-950/60 dark:text-brand-100 shadow-xs'
                      : 'text-neutral-700 hover:bg-neutral-100',
                  ]}
                >
                  <div class="flex items-center gap-3 min-w-0 pr-3">
                    <!-- Icon Box -->
                    <div
                      class={[
                        'flex size-8 shrink-0 items-center justify-center rounded-lg transition-colors',
                        isSelected
                          ? 'bg-brand-600 text-white shadow-2xs'
                          : 'bg-neutral-100 text-neutral-500 group-hover:bg-neutral-200',
                      ]}
                    >
                      {#if item.icon === 'students' || item.icon === 'teachers'}
                        <Users class="size-4.5" />
                      {:else if item.icon === 'classes'}
                        <UserGroup class="size-4.5" />
                      {:else if item.icon === 'book'}
                        <BookOpen class="size-4.5" />
                      {:else if item.icon === 'academic'}
                        <AcademicCap class="size-4.5" />
                      {:else if item.icon === 'schedule'}
                        <CalendarDays class="size-4.5" />
                      {:else if item.icon === 'attendance'}
                        <ClipboardDocumentCheck class="size-4.5" />
                      {:else if item.icon === 'finance'}
                        <Banknotes class="size-4.5" />
                      {:else if item.icon === 'action'}
                        <Sparkles class="size-4.5" />
                      {:else if item.icon === 'settings'}
                        <Cog6Tooth class="size-4.5" />
                      {:else}
                        <DocumentText class="size-4.5" />
                      {/if}
                    </div>

                    <!-- Texts -->
                    <div class="min-w-0 flex-1">
                      <div class="flex items-center gap-2">
                        <span class="truncate text-xs sm:text-sm font-semibold {isSelected ? 'text-brand-950 dark:text-brand-50' : 'text-neutral-800'}">
                          {item.title}
                        </span>
                        {#if item.badge}
                          <span class="inline-flex items-center rounded-sm bg-neutral-200/70 px-1.5 py-0.2 text-3xs font-medium text-neutral-600">
                            {item.badge}
                          </span>
                        {/if}
                      </div>
                      {#if item.subtitle}
                        <p class="truncate text-2xs text-neutral-500 mt-0.5">
                          {item.subtitle}
                        </p>
                      {/if}
                    </div>
                  </div>

                  <!-- Right Action Key / Arrow -->
                  <div class="flex items-center shrink-0">
                    {#if isSelected}
                      <span class="inline-flex items-center gap-1 rounded-md bg-brand-600/10 dark:bg-brand-400/20 px-2 py-0.5 text-3xs font-semibold text-brand-700 dark:text-brand-300">
                        <span>Pilih</span>
                        <ArrowUturnLeft class="size-3" />
                      </span>
                    {:else}
                      <ArrowRight class="size-3.5 text-neutral-400 opacity-0 group-hover:opacity-100 transition-opacity" />
                    {/if}
                  </div>
                </button>
              {/each}
            </div>
          </div>
        {/each}
      {/if}
    </div>

    <!-- ── Search Footer (Shortcut Guide ala DocSearch) ────── -->
    <div class="flex items-center justify-between border-t border-neutral-200 bg-neutral-50/75 px-4 py-2.5 text-3xs text-neutral-500">
      <div class="flex items-center gap-3">
        <span class="inline-flex items-center gap-1">
          <kbd class="rounded border border-neutral-200 bg-neutral-0 px-1.5 py-0.5 font-semibold text-neutral-700 shadow-2xs">↵</kbd>
          <span>Pilih</span>
        </span>
        <span class="inline-flex items-center gap-1">
          <kbd class="rounded border border-neutral-200 bg-neutral-0 px-1.5 py-0.5 font-semibold text-neutral-700 shadow-2xs">↑</kbd>
          <kbd class="rounded border border-neutral-200 bg-neutral-0 px-1.5 py-0.5 font-semibold text-neutral-700 shadow-2xs">↓</kbd>
          <span>Navigasi</span>
        </span>
        <span class="inline-flex items-center gap-1">
          <kbd class="rounded border border-neutral-200 bg-neutral-0 px-1.5 py-0.5 font-semibold text-neutral-700 shadow-2xs">esc</kbd>
          <span>Tutup</span>
        </span>
      </div>

      <div class="flex items-center gap-1 text-neutral-400 font-medium">
        <Sparkles class="size-3.5 text-brand-500" />
        <span>EduLink Search</span>
      </div>
    </div>
  </div>
</dialog>
