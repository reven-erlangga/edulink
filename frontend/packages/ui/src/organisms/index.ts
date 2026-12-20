/**
 * Organisms — region UI yang utuh dan bisa berinteraksi.
 *
 * LAYER: organisms (di atas molecules)
 * Import: atoms, molecules, layout, charts. TIDAK boleh import organisms lain
 * satu sama lain yang membentuk siklus.
 *
 * Aturan:
 * - Boleh punya state UI (selected, collapsed, loading).
 * - Boleh menerima data dari server (serializable) lalu merender.
 * - TIDAK boleh melakukan data fetching sendiri — itu tugas page/app.
 * - TIDAK boleh berisi aturan bisnis (itu domain, plans/07).
 */

export { default as Sidebar } from './Sidebar.svelte';
export { default as Topbar } from './Topbar.svelte';
export { default as MobileNav } from './MobileNav.svelte';
export { default as PageHeader } from './PageHeader.svelte';
export { default as DashboardGrid } from './DashboardGrid.svelte';

export { default as WelcomeCard } from './WelcomeCard.svelte';
export { default as ChartCard } from './ChartCard.svelte';
export { default as ListCard } from './ListCard.svelte';
export { default as TodoCard } from './TodoCard.svelte';
export { default as SummaryTiles } from './SummaryTiles.svelte';
export { default as QuickLinks } from './QuickLinks.svelte';
export { default as MiniCalendar } from './MiniCalendar.svelte';
export { default as AttendanceGrid } from './AttendanceGrid.svelte';
export { default as DataTable } from './DataTable.svelte';
export { default as GradeGrid } from './GradeGrid.svelte';
export { DataGrid, EntityCard, GridHeaderActions, ExportModal } from './data-grid';

export { default as NotificationPanel } from './notification-panel/NotificationPanel.svelte';
export { default as MessagePanel } from './message-panel/MessagePanel.svelte';
export { default as ReportsPanel } from './reports-panel/ReportsPanel.svelte';
export { default as CommandPalette } from './command-palette/CommandPalette.svelte';
export * from './notification-panel/notification-panel.types';
export * from './message-panel/message-panel.types';
export * from './reports-panel/reports-panel.types';
export * from './command-palette/command-palette.types';
export * from './topbar/topbar.types';

export type { NavNode, NavSection, ShellArea } from './nav.types';
export type { TodoStatus } from './TodoCard.svelte';
export type { AttendanceStatus, AttendanceRowInput } from './AttendanceGrid.svelte';
export type { DataColumn, DataRow } from './DataTable.svelte';
export type { GradeRowInput } from './GradeGrid.svelte';
export type * from './data-grid/data-grid.types';