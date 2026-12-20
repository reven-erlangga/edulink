<!--
  ATOM · Icon
  Render ikon Heroicons (outline, via svelte-heros-v2) berdasarkan nama dari
  registry `icons/paths.ts`. API pemanggil tidak berubah (`name`/`size`/`class`)
  — gaya stroke Heroicons kini konsisten di seluruh aplikasi.

  Ikon selalu **dekoratif** (`aria-hidden`). Label teks SELALU disediakan
  pemanggil — baik lewat `IconButton label=`, `aria-label`, atau teks di samping.
  Ini aturan a11y, bukan preferensi.
-->
<script lang="ts">
  import type { Component } from 'svelte';
  import type { ClassValue } from 'svelte/elements';
  import type { IconName } from '../icons/paths';

  import Squares2x2 from 'svelte-heros-v2/Squares2x2.svelte';
  import AcademicCap from 'svelte-heros-v2/AcademicCap.svelte';
  import UserGroup from 'svelte-heros-v2/UserGroup.svelte';
  import RectangleGroup from 'svelte-heros-v2/RectangleGroup.svelte';
  import ClipboardDocumentCheck from 'svelte-heros-v2/ClipboardDocumentCheck.svelte';
  import ChartBar from 'svelte-heros-v2/ChartBar.svelte';
  import DocumentChartBar from 'svelte-heros-v2/DocumentChartBar.svelte';
  import CalendarDays from 'svelte-heros-v2/CalendarDays.svelte';
  import Banknotes from 'svelte-heros-v2/Banknotes.svelte';
  import Cog6Tooth from 'svelte-heros-v2/Cog6Tooth.svelte';
  import Megaphone from 'svelte-heros-v2/Megaphone.svelte';
  import BookOpen from 'svelte-heros-v2/BookOpen.svelte';
  import Identification from 'svelte-heros-v2/Identification.svelte';
  import DocumentText from 'svelte-heros-v2/DocumentText.svelte';
  import Lifebuoy from 'svelte-heros-v2/Lifebuoy.svelte';
  import UserCircle from 'svelte-heros-v2/UserCircle.svelte';
  import BuildingLibrary from 'svelte-heros-v2/BuildingLibrary.svelte';
  import DocumentPlus from 'svelte-heros-v2/DocumentPlus.svelte';
  import MagnifyingGlass from 'svelte-heros-v2/MagnifyingGlass.svelte';
  import Plus from 'svelte-heros-v2/Plus.svelte';
  import PencilSquare from 'svelte-heros-v2/PencilSquare.svelte';
  import Trash from 'svelte-heros-v2/Trash.svelte';
  import ArrowDownTray from 'svelte-heros-v2/ArrowDownTray.svelte';
  import ArrowUpTray from 'svelte-heros-v2/ArrowUpTray.svelte';
  import Funnel from 'svelte-heros-v2/Funnel.svelte';
  import Printer from 'svelte-heros-v2/Printer.svelte';
  import ArrowPath from 'svelte-heros-v2/ArrowPath.svelte';
  import Check from 'svelte-heros-v2/Check.svelte';
  import XMark from 'svelte-heros-v2/XMark.svelte';
  import ChevronDown from 'svelte-heros-v2/ChevronDown.svelte';
  import ChevronUp from 'svelte-heros-v2/ChevronUp.svelte';
  import ChevronRight from 'svelte-heros-v2/ChevronRight.svelte';
  import ChevronLeft from 'svelte-heros-v2/ChevronLeft.svelte';
  import EllipsisVertical from 'svelte-heros-v2/EllipsisVertical.svelte';
  import Calendar from 'svelte-heros-v2/Calendar.svelte';
  import Clock from 'svelte-heros-v2/Clock.svelte';
  import Bell from 'svelte-heros-v2/Bell.svelte';
  import ArrowRightOnRectangle from 'svelte-heros-v2/ArrowRightOnRectangle.svelte';
  import Bars3 from 'svelte-heros-v2/Bars3.svelte';
  import ArrowsPointingOut from 'svelte-heros-v2/ArrowsPointingOut.svelte';
  import InformationCircle from 'svelte-heros-v2/InformationCircle.svelte';
  import ExclamationTriangle from 'svelte-heros-v2/ExclamationTriangle.svelte';
  import CheckCircle from 'svelte-heros-v2/CheckCircle.svelte';
  import CurrencyDollar from 'svelte-heros-v2/CurrencyDollar.svelte';
  import Eye from 'svelte-heros-v2/Eye.svelte';
  import Home from 'svelte-heros-v2/Home.svelte';
  import ArrowsRightLeft from 'svelte-heros-v2/ArrowsRightLeft.svelte';
  import Sun from 'svelte-heros-v2/Sun.svelte';
  import Moon from 'svelte-heros-v2/Moon.svelte';
  import ChatBubbleLeft from 'svelte-heros-v2/ChatBubbleLeft.svelte';
  import ListBullet from 'svelte-heros-v2/ListBullet.svelte';
  import Phone from 'svelte-heros-v2/Phone.svelte';
  import Envelope from 'svelte-heros-v2/Envelope.svelte';
  import ArrowUp from 'svelte-heros-v2/ArrowUp.svelte';
  import ArrowDown from 'svelte-heros-v2/ArrowDown.svelte';

  interface Props {
    name: IconName;
    /** Ukuran — default mengikuti ukuran teks */
    size?: 'xs' | 'sm' | 'md' | 'lg';
    class?: ClassValue;
  }

  let { name, size, class: className = '' }: Props = $props();

  type HeroIconComponent = Component<{
    class?: string | undefined;
    role?: string | undefined;
    'aria-hidden'?: boolean | 'true' | 'false' | undefined;
  }>;

  const HEROICONS: Record<IconName, HeroIconComponent> = {
    dashboard: Squares2x2,
    students: AcademicCap,
    teachers: UserGroup,
    classes: RectangleGroup,
    attendance: ClipboardDocumentCheck,
    grades: ChartBar,
    reports: DocumentChartBar,
    schedule: CalendarDays,
    billing: Banknotes,
    settings: Cog6Tooth,
    announcements: Megaphone,
    library: BookOpen,
    hr: Identification,
    content: DocumentText,
    support: Lifebuoy,
    profile: UserCircle,
    school: BuildingLibrary,
    ppdb: DocumentPlus,
    search: MagnifyingGlass,
    plus: Plus,
    edit: PencilSquare,
    trash: Trash,
    download: ArrowDownTray,
    upload: ArrowUpTray,
    filter: Funnel,
    print: Printer,
    refresh: ArrowPath,
    check: Check,
    close: XMark,
    chevronDown: ChevronDown,
    chevronUp: ChevronUp,
    arrowUp: ArrowUp,
    arrowDown: ArrowDown,
    chevronRight: ChevronRight,
    chevronLeft: ChevronLeft,
    more: EllipsisVertical,
    calendar: Calendar,
    clock: Clock,
    bell: Bell,
    logout: ArrowRightOnRectangle,
    menu: Bars3,
    expand: ArrowsPointingOut,
    info: InformationCircle,
    warning: ExclamationTriangle,
    success: CheckCircle,
    dollar: CurrencyDollar,
    eye: Eye,
    home: Home,
    swap: ArrowsRightLeft,
    sun: Sun,
    moon: Moon,
    chat: ChatBubbleLeft,
    chart: ChartBar,
    grid: Squares2x2,
    list: ListBullet,
    phone: Phone,
    mail: Envelope,
  };

  const SIZES = {
    xs: 'size-3',
    sm: 'size-4',
    md: 'size-5',
    lg: 'size-6',
  } as const;

  function toClassString(value: unknown): string {
    if (!value) return '';
    if (typeof value === 'string') return value;
    if (Array.isArray(value)) return value.map(toClassString).filter(Boolean).join(' ');
    if (typeof value === 'object') {
      return Object.entries(value as Record<string, unknown>)
        .filter(([, active]) => Boolean(active))
        .map(([key]) => key)
        .join(' ');
    }
    return '';
  }

  const HeroIcon = $derived(HEROICONS[name]);
  const classes = $derived([size ? SIZES[size] : '', toClassString(className)].filter(Boolean).join(' '));
</script>

<HeroIcon class={classes} role="presentation" aria-hidden={true} />
