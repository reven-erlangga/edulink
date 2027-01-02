import type { Router } from 'framework7/types';
import AttendancePage from './pages/AttendancePage.svelte';
import AttendanceDetailPage from './pages/AttendanceDetailPage.svelte';
import CheckinPage from './pages/CheckinPage.svelte';
import BillsPage from './pages/BillsPage.svelte';
import ExamsPage from './pages/ExamsPage.svelte';
import ExamTakePage from './pages/ExamTakePage.svelte';
import CallbackPage from './pages/CallbackPage.svelte';
import ForgotPasswordPage from './pages/ForgotPasswordPage.svelte';
import GradesPage from './pages/GradesPage.svelte';
import HomePage from './pages/HomePage.svelte';
import NotificationsPage from './pages/NotificationsPage.svelte';
import ProfilePage from './pages/ProfilePage.svelte';
import ScheduleDetailPage from './pages/ScheduleDetailPage.svelte';
import SchedulePage from './pages/SchedulePage.svelte';
import SettingsDevicesPage from './pages/SettingsDevicesPage.svelte';
import SettingsPasswordPage from './pages/SettingsPasswordPage.svelte';
import SettingsProfilePage from './pages/SettingsProfilePage.svelte';
import GroupsPage from './pages/GroupsPage.svelte';
import AssignmentsPage from './pages/AssignmentsPage.svelte';
import AssignmentDetailPage from './pages/AssignmentDetailPage.svelte';
import VideosPage from './pages/VideosPage.svelte';
import AnnouncementsPage from './pages/AnnouncementsPage.svelte';
import MaterialsPage from './pages/MaterialsPage.svelte';
import ExtracurricularsPage from './pages/ExtracurricularsPage.svelte';
import ChatRoomPage from './pages/ChatRoomPage.svelte';

export const routes: Router.RouteParameters[] = [
  { path: '/', component: HomePage },
  { path: '/schedule', component: SchedulePage },
  { path: '/schedule/:id', component: ScheduleDetailPage },
  { path: '/grades', component: GradesPage },
  { path: '/attendance/checkin', component: CheckinPage },
  { path: '/attendance/checkin/:sessionId', component: CheckinPage },
  { path: '/attendance/detail/:sessionId', component: AttendanceDetailPage },
  { path: '/attendance', component: AttendancePage },
  { path: '/bills', component: BillsPage },
  { path: '/assignments', component: AssignmentsPage },
  { path: '/assignments/:assignmentId', component: AssignmentDetailPage },
  { path: '/videos', component: VideosPage },
  { path: '/announcements', component: AnnouncementsPage },
  { path: '/materials', component: MaterialsPage },
  { path: '/extracurriculars', component: ExtracurricularsPage },
  { path: '/exams', component: ExamsPage },
  { path: '/exams/:examId', component: ExamTakePage },
  { path: '/groups', component: GroupsPage },
  { path: '/groups/:roomId', component: ChatRoomPage },
  { path: '/notifications', component: NotificationsPage },
  { path: '/profile', component: ProfilePage },
  { path: '/settings/profile', component: SettingsProfilePage },
  { path: '/settings/devices', component: SettingsDevicesPage },
  { path: '/settings/password', component: SettingsPasswordPage },
  { path: '/auth/callback', component: CallbackPage },
  { path: '/forgot-password', component: ForgotPasswordPage },
] as unknown as Router.RouteParameters[];
