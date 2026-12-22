export interface CourseSyllabus {
  courseId: string;
  courseName: string;
  subjectCode: string;
  gradeLevel: string;
  semester: string;
  academicYear: string;
  teacherName: string;
  totalSessions: number;
  cpDescription: string;
  atpSummary: string;
  sessions: SyllabusSession[];
}

export interface SyllabusSession {
  sessionNumber: number;
  title: string;
  targetCompetency: string; // CP / ATP
  learningPlan: string; // RPP ringkas
  datePlanned: string;
  durationMinutes: number;
  status: 'completed' | 'ongoing' | 'planned';
  materialsCount: number;
  hasAssignment: boolean;
}

export interface SyllabusTimelineStrings {
  atpTitle: string;
  badgeCompleted: string;
  badgeOngoing: string;
  badgePlanned: string;
  cancel: string;
  codeLabel: string;
  cpTitle: string;
  editRpp: string;
  editSessionPrefix: string;
  fieldDate: string;
  fieldPlan: string;
  fieldSessionTopic: string;
  fieldStatus: string;
  fieldTarget: string;
  hasAssignment: string;
  legendCompleted: string;
  legendOngoing: string;
  legendPlanned: string;
  materialsSuffix: string;
  minutesSuffix: string;
  optOngoing: string;
  planLabel: string;
  progressTitle: string;
  saveChanges: string;
  sessionsSuffix: string;
  tabAll: string;
  tabPart: string;
  tabPart1: string;
  tabPart2: string;
  targetLabel: string;
  teacherLabel: string;
}
