import type { Router } from 'framework7/types';
import AnalyticsPage from './pages/AnalyticsPage.svelte';
import AnnouncementsPage from './pages/AnnouncementsPage.svelte';
import AssignmentDetailPage from './pages/AssignmentDetailPage.svelte';
import AssignmentsPage from './pages/AssignmentsPage.svelte';
import AttendancePage from './pages/AttendancePage.svelte';
import AttendanceRecapPage from './pages/AttendanceRecapPage.svelte';
import CallbackPage from './pages/CallbackPage.svelte';
import ForgotPasswordPage from './pages/ForgotPasswordPage.svelte';
import ClassesPage from './pages/ClassesPage.svelte';
import ExtracurricularsPage from './pages/ExtracurricularsPage.svelte';
import ExamsPage from './pages/ExamsPage.svelte';
import ExamDetailPage from './pages/ExamDetailPage.svelte';
import AssessmentsPage from './pages/AssessmentsPage.svelte';
import GradeClassPage from './pages/GradeClassPage.svelte';
import GradeInputPage from './pages/GradeInputPage.svelte';
import GradeNewPage from './pages/GradeNewPage.svelte';
import GradesPage from './pages/GradesPage.svelte';
import HomePage from './pages/HomePage.svelte';
import LeavePage from './pages/LeavePage.svelte';
import NotificationsPage from './pages/NotificationsPage.svelte';
import ProfilePage from './pages/ProfilePage.svelte';
import ReportsPage from './pages/ReportsPage.svelte';
import ScheduleDetailPage from './pages/ScheduleDetailPage.svelte';
import SchedulePage from './pages/SchedulePage.svelte';
import SettingsDevicesPage from './pages/SettingsDevicesPage.svelte';
import SettingsPasswordPage from './pages/SettingsPasswordPage.svelte';
import SettingsProfilePage from './pages/SettingsProfilePage.svelte';
import StudentPage from './pages/StudentPage.svelte';
import GroupsPage from './pages/GroupsPage.svelte';
import ChatRoomPage from './pages/ChatRoomPage.svelte';
import TasksPage from './pages/TasksPage.svelte';
import VideosPage from './pages/VideosPage.svelte';
import MaterialsPage from './pages/MaterialsPage.svelte';
import MasterDataPage from './pages/MasterDataPage.svelte';
import AllServicesPage from './pages/AllServicesPage.svelte';

export const routes: Router.RouteParameters[] = [
  { path: '/', component: HomePage },
  { path: '/tasks', component: TasksPage },
  { path: '/attendance', component: AttendancePage },
  { path: '/attendance/recap', component: AttendanceRecapPage },
  { path: '/grades', component: GradesPage },
  { path: '/grades/new', component: GradeNewPage },
  { path: '/grades/input', component: GradeInputPage },
  { path: '/grades/assessments', component: AssessmentsPage },
  { path: '/grades/:classId', component: GradeClassPage },
  { path: '/classes', component: ClassesPage },
  { path: '/master-data', component: MasterDataPage },
  { path: '/services', component: AllServicesPage },
  { path: '/students/:id', component: StudentPage },
  { path: '/schedule', component: SchedulePage },
  { path: '/schedule/:id', component: ScheduleDetailPage },
  { path: '/assignments', component: AssignmentsPage },
  { path: '/assignments/:id', component: AssignmentDetailPage },
  { path: '/exams', component: ExamsPage },
  { path: '/exams/:id', component: ExamDetailPage },
  { path: '/announcements', component: AnnouncementsPage },
  { path: '/videos', component: VideosPage },
  { path: '/materials', component: MaterialsPage },
  { path: '/reports', component: ReportsPage },
  { path: '/analytics', component: AnalyticsPage },
  { path: '/leave', component: LeavePage },
  { path: '/extracurriculars', component: ExtracurricularsPage },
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
