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

export { default as Sidebar } from './sidebar/Sidebar.svelte';
export { default as Topbar } from './topbar/Topbar.svelte';
export { default as MobileNav } from './mobile-nav/MobileNav.svelte';
export { default as PageHeader } from './page-header/PageHeader.svelte';
export { default as DashboardGrid } from './dashboard-grid/DashboardGrid.svelte';

export { default as WelcomeCard } from './welcome-card/WelcomeCard.svelte';
export { default as ChartCard } from './chart-card/ChartCard.svelte';
export { default as ListCard } from './list-card/ListCard.svelte';
export { default as TodoCard } from './todo-card/TodoCard.svelte';
export { default as SummaryTiles } from './summary-tiles/SummaryTiles.svelte';
export { default as QuickLinks } from './quick-links/QuickLinks.svelte';
export { default as MiniCalendar } from './mini-calendar/MiniCalendar.svelte';
export { default as AttendanceGrid } from './attendance-grid/AttendanceGrid.svelte';
export { default as DataTable } from './data-table/DataTable.svelte';
export { default as GradeGrid } from './grade-grid/GradeGrid.svelte';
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
export type { TodoStatus } from './todo-card/TodoCard.svelte';
export type { AttendanceStatus, AttendanceRowInput } from './attendance-grid/AttendanceGrid.svelte';
export type { DataColumn, DataRow, DataFilterDef } from './data-table/DataTable.svelte';
export type { GradeRowInput } from './grade-grid/GradeGrid.svelte';
export type * from './data-grid/data-grid.types';
export { default as VideoEmbedBox } from './video-embed-box/VideoEmbedBox.svelte';
export * from './video-embed-box/video-embed-box.types';
export { default as AttendanceOfflineQueue } from './attendance-offline-queue/AttendanceOfflineQueue.svelte';
export * from './attendance-offline-queue/attendance-offline-queue.types';export { default as ProfileTabs } from './profile-tabs/ProfileTabs.svelte';
export * from './profile-tabs/profile-tabs.types';
export { default as MaterialLibrary } from './material-library/MaterialLibrary.svelte';
export * from './material-library/material-library.types';
export { default as VideoLibrary } from './video-library/VideoLibrary.svelte';
export * from './video-library/video-library.types';
export { default as VideoPlayer } from './video-player/VideoPlayer.svelte';
export * from './video-player/video-player.types';
export { default as DiscussionForum } from './discussion-forum/DiscussionForum.svelte';
export * from './discussion-forum/discussion-forum.types';
export { default as MaterialManager } from './material-manager/MaterialManager.svelte';
export * from './material-manager/material-manager.types';
export { default as SyllabusTimeline } from './syllabus-timeline/SyllabusTimeline.svelte';
export * from './syllabus-timeline/syllabus-timeline.types';
