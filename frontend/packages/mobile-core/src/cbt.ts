/** API CBT / ujian daring (plans/32) — shared teacher & education PWA. */
import { gql, ApiError } from './api';
import { getAccessToken } from './auth';
import { getApiConfig } from './config';

export type ProctorEventType =
  | 'tab_hidden'
  | 'tab_visible'
  | 'window_blur'
  | 'focus_return'
  | 'fullscreen_enter'
  | 'fullscreen_exit'
  | 'copy'
  | 'cut'
  | 'paste'
  | 'context_menu'
  | 'pagehide'
  | 'print_attempt'
  | 'heartbeat';

export interface ExamOptionInput {
  label: string;
  isCorrect: boolean;
}

export interface ExamTeacherOption {
  id: string;
  label: string;
  isCorrect: boolean;
  position: number;
}

export interface ExamTeacherQuestion {
  id: string;
  questionType: string;
  prompt: string;
  points: number;
  position: number;
  options: ExamTeacherOption[];
}

export interface ExamItem {
  id: string;
  schoolId: string;
  classId: string;
  className: string;
  subjectId: string | null;
  subjectName: string | null;
  title: string;
  description: string | null;
  startAt: string;
  endAt: string;
  durationMinutes: number;
  shuffleQuestions: boolean;
  shuffleOptions: boolean;
  showResult: boolean;
  proctoringEnabled: boolean;
  tabSwitchDetection: boolean;
  fullscreenRequired: boolean;
  blockCopyPaste: boolean;
  maxViolations: number;
  status: string;
  questionCount: number;
  totalPoints: number;
  attemptCount: number;
  submittedCount: number;
  createdAt: string;
  questions: ExamTeacherQuestion[];
}

export interface ExamDefaults {
  proctoringEnabled: boolean;
  tabSwitchDetection: boolean;
  fullscreenRequired: boolean;
  blockCopyPaste: boolean;
  maxViolations: number;
  debounceSeconds: number;
  armDelayMs: number;
  heartbeatSeconds: number;
  graceSeconds: number;
  countedEvents: string[];
}

export interface ExamMonitorAttempt {
  attemptId: string;
  studentId: string;
  studentName: string;
  nis: string;
  status: string;
  startedAt: string;
  expiresAt: string;
  submittedAt: string | null;
  score: number | null;
  maxScore: number | null;
  violationCount: number;
  maxViolations: number;
  lastSeenAt: string | null;
  eventCount: number;
  countedEventCount: number;
  lastEventType: string | null;
  lastEventAt: string | null;
  submitReason: string | null;
}

export interface ExamProctorEventItem {
  id: string;
  eventType: string;
  counted: boolean;
  occurredAt: string;
  clientTs: string | null;
}

export interface MyExamItem {
  id: string;
  title: string;
  description: string | null;
  className: string;
  subjectName: string | null;
  startAt: string;
  endAt: string;
  durationMinutes: number;
  showResult: boolean;
  proctoringEnabled: boolean;
  tabSwitchDetection: boolean;
  fullscreenRequired: boolean;
  blockCopyPaste: boolean;
  maxViolations: number;
  phase: 'upcoming' | 'open' | 'closed' | string;
  canStart: boolean;
  attemptId: string | null;
  attemptStatus: string | null;
  score: number | null;
  maxScore: number | null;
  submittedAt: string | null;
  violationCount: number;
}

export interface ExamAttemptOption {
  id: string;
  label: string;
  position: number;
}

export interface ExamAttemptQuestion {
  id: string;
  prompt: string;
  points: number;
  position: number;
  options: ExamAttemptOption[];
  selectedOptionId: string | null;
  isCorrect: boolean | null;
  correctOptionId: string | null;
}

export interface ExamAttempt {
  id: string;
  examId: string;
  examTitle: string;
  className: string;
  subjectName: string | null;
  status: string;
  startedAt: string;
  expiresAt: string;
  submittedAt: string | null;
  serverTime: string;
  score: number | null;
  maxScore: number | null;
  showResult: boolean;
  proctoringEnabled: boolean;
  tabSwitchDetection: boolean;
  fullscreenRequired: boolean;
  blockCopyPaste: boolean;
  maxViolations: number;
  armDelayMs: number;
  heartbeatSeconds: number;
  graceSeconds: number;
  violationCount: number;
  submitReason: string | null;
  questions: ExamAttemptQuestion[];
}

export interface ExamAttemptStatus {
  attemptId: string;
  status: string;
  remainingSeconds: number;
  expiresAt: string;
  serverTime: string;
  answeredCount: number;
  questionCount: number;
  violationCount: number;
  maxViolations: number;
  autoSubmitted: boolean;
  submitReason: string | null;
  score: number | null;
  maxScore: number | null;
}

export interface ExamSaveAnswerResult extends ExamAttemptStatus {
  saved: boolean;
}

export interface ExamProctorResult {
  attemptId: string;
  eventType: string;
  counted: boolean;
  violationCount: number;
  maxViolations: number;
  remainingWarnings: number;
  autoSubmitted: boolean;
  status: string;
  remainingSeconds: number;
  serverTime: string;
  message: string;
}

export interface ExamAttemptEventsResult {
  attemptId: string;
  events: ExamProctorEventItem[];
}

const EXAM_FIELDS = `id schoolId classId className subjectId subjectName title description startAt endAt
  durationMinutes shuffleQuestions shuffleOptions showResult proctoringEnabled tabSwitchDetection
  fullscreenRequired blockCopyPaste maxViolations status questionCount totalPoints attemptCount
  submittedCount createdAt`;

const ATTEMPT_FIELDS = `id examId examTitle className subjectName status startedAt expiresAt submittedAt
  serverTime score maxScore showResult proctoringEnabled tabSwitchDetection fullscreenRequired
  blockCopyPaste maxViolations armDelayMs heartbeatSeconds graceSeconds violationCount submitReason`;

const STATUS_FIELDS = `attemptId status remainingSeconds expiresAt serverTime answeredCount questionCount
  violationCount maxViolations autoSubmitted submitReason score maxScore`;

// ── Guru / admin ─────────────────────────────────────────────────────────────
export async function getExamConfigDefaults(schoolId?: string | null): Promise<ExamDefaults> {
  const data = await gql<{ examConfigDefaults: ExamDefaults }>(
    getApiConfig(),
    `query($s: ID) { examConfigDefaults(schoolId: $s) {
      proctoringEnabled tabSwitchDetection fullscreenRequired blockCopyPaste maxViolations
      debounceSeconds armDelayMs heartbeatSeconds graceSeconds countedEvents
    } }`,
    { s: schoolId ?? null },
  );
  return data.examConfigDefaults;
}

export async function getExams(classId?: string | null): Promise<ExamItem[]> {
  const data = await gql<{ exams: ExamItem[] }>(
    getApiConfig(),
    `query($c: ID) { exams(classId: $c) { ${EXAM_FIELDS} questions { id questionType prompt points position options { id label isCorrect position } } } }`,
    { c: classId ?? null },
  );
  return data.exams ?? [];
}

export async function getExamDetail(examId: string): Promise<ExamItem> {
  const data = await gql<{ examDetail: ExamItem }>(
    getApiConfig(),
    `query($id: ID!) { examDetail(examId: $id) {
      ${EXAM_FIELDS}
      questions { id questionType prompt points position options { id label isCorrect position } }
    } }`,
    { id: examId },
  );
  return data.examDetail;
}

export async function createExam(input: {
  classId: string;
  subjectId?: string | null;
  title: string;
  description?: string | null;
  startAt: string;
  endAt: string;
  durationMinutes: number;
  shuffleQuestions?: boolean;
  shuffleOptions?: boolean;
  showResult?: boolean;
  proctoringEnabled?: boolean | null;
  tabSwitchDetection?: boolean | null;
  fullscreenRequired?: boolean | null;
  blockCopyPaste?: boolean | null;
  maxViolations?: number | null;
}): Promise<ExamItem> {
  const data = await gql<{ createExam: ExamItem }>(
    getApiConfig(),
    `mutation($c: ID!, $sub: ID, $t: String!, $d: String, $sa: String!, $ea: String!, $dur: Int!,
      $sq: Boolean!, $so: Boolean!, $sr: Boolean!, $pe: Boolean, $tsd: Boolean, $fr: Boolean, $bcp: Boolean, $mv: Int) {
      createExam(classId: $c, subjectId: $sub, title: $t, description: $d, startAt: $sa, endAt: $ea,
        durationMinutes: $dur, shuffleQuestions: $sq, shuffleOptions: $so, showResult: $sr,
        proctoringEnabled: $pe, tabSwitchDetection: $tsd, fullscreenRequired: $fr,
        blockCopyPaste: $bcp, maxViolations: $mv) {
        ${EXAM_FIELDS} questions { id questionType prompt points position options { id label isCorrect position } }
      }
    }`,
    {
      c: input.classId,
      sub: input.subjectId ?? null,
      t: input.title,
      d: input.description ?? null,
      sa: input.startAt,
      ea: input.endAt,
      dur: input.durationMinutes,
      sq: Boolean(input.shuffleQuestions),
      so: Boolean(input.shuffleOptions),
      sr: input.showResult !== false,
      pe: input.proctoringEnabled ?? null,
      tsd: input.tabSwitchDetection ?? null,
      fr: input.fullscreenRequired ?? null,
      bcp: input.blockCopyPaste ?? null,
      mv: input.maxViolations ?? null,
    },
  );
  return data.createExam;
}

export async function addExamQuestion(
  examId: string,
  prompt: string,
  points: number,
  options: ExamOptionInput[],
): Promise<ExamTeacherQuestion> {
  const data = await gql<{ addExamQuestion: ExamTeacherQuestion }>(
    getApiConfig(),
    `mutation($e: ID!, $p: String!, $pts: Float!, $opts: [ExamOptionInput!]!) {
      addExamQuestion(examId: $e, prompt: $p, points: $pts, options: $opts) {
        id questionType prompt points position options { id label isCorrect position }
      }
    }`,
    { e: examId, p: prompt, pts: points, opts: options },
  );
  return data.addExamQuestion;
}

export async function deleteExamQuestion(questionId: string): Promise<boolean> {
  const data = await gql<{ deleteExamQuestion: boolean }>(
    getApiConfig(),
    `mutation($q: ID!) { deleteExamQuestion(questionId: $q) }`,
    { q: questionId },
  );
  return Boolean(data.deleteExamQuestion);
}

export async function publishExam(examId: string): Promise<ExamItem> {
  const data = await gql<{ publishExam: ExamItem }>(
    getApiConfig(),
    `mutation($id: ID!) { publishExam(examId: $id) {
      ${EXAM_FIELDS} questions { id questionType prompt points position options { id label isCorrect position } }
    } }`,
    { id: examId },
  );
  return data.publishExam;
}

export async function closeExam(examId: string): Promise<ExamItem> {
  const data = await gql<{ closeExam: ExamItem }>(
    getApiConfig(),
    `mutation($id: ID!) { closeExam(examId: $id) {
      ${EXAM_FIELDS} questions { id questionType prompt points position options { id label isCorrect position } }
    } }`,
    { id: examId },
  );
  return data.closeExam;
}

export async function deleteExam(examId: string): Promise<boolean> {
  const data = await gql<{ deleteExam: boolean }>(
    getApiConfig(),
    `mutation($id: ID!) { deleteExam(examId: $id) }`,
    { id: examId },
  );
  return Boolean(data.deleteExam);
}

export async function getExamAttempts(examId: string): Promise<ExamMonitorAttempt[]> {
  const data = await gql<{ examAttempts: ExamMonitorAttempt[] }>(
    getApiConfig(),
    `query($id: ID!) { examAttempts(examId: $id) {
      attemptId studentId studentName nis status startedAt expiresAt submittedAt score maxScore
      violationCount maxViolations lastSeenAt eventCount countedEventCount lastEventType lastEventAt submitReason
    } }`,
    { id: examId },
  );
  return data.examAttempts ?? [];
}

export async function getExamAttemptEvents(attemptId: string): Promise<ExamProctorEventItem[]> {
  const data = await gql<{ examAttemptEvents: ExamProctorEventItem[] }>(
    getApiConfig(),
    `query($id: ID!) { examAttemptEvents(attemptId: $id) { id eventType counted occurredAt clientTs } }`,
    { id: attemptId },
  );
  return data.examAttemptEvents ?? [];
}

// ── Siswa ────────────────────────────────────────────────────────────────────
export async function getMyExams(): Promise<MyExamItem[]> {
  const data = await gql<{ myExams: MyExamItem[] }>(
    getApiConfig(),
    `query { myExams {
      id title description className subjectName startAt endAt durationMinutes showResult
      proctoringEnabled tabSwitchDetection fullscreenRequired blockCopyPaste maxViolations
      phase canStart attemptId attemptStatus score maxScore submittedAt violationCount
    } }`,
  );
  return data.myExams ?? [];
}

export async function getMyExam(examId: string): Promise<MyExamItem> {
  const data = await gql<{ myExam: MyExamItem }>(
    getApiConfig(),
    `query($id: ID!) { myExam(examId: $id) {
      id title description className subjectName startAt endAt durationMinutes showResult
      proctoringEnabled tabSwitchDetection fullscreenRequired blockCopyPaste maxViolations
      phase canStart attemptId attemptStatus score maxScore submittedAt violationCount
    } }`,
    { id: examId },
  );
  return data.myExam;
}

export async function startExamAttempt(examId: string): Promise<ExamAttempt> {
  const data = await gql<{ startExamAttempt: ExamAttempt }>(
    getApiConfig(),
    `mutation($id: ID!) { startExamAttempt(examId: $id) {
      ${ATTEMPT_FIELDS}
      questions { id prompt points position selectedOptionId isCorrect correctOptionId
        options { id label position } }
    } }`,
    { id: examId },
  );
  return data.startExamAttempt;
}

export async function getExamAttempt(attemptId: string): Promise<ExamAttempt> {
  const data = await gql<{ examAttempt: ExamAttempt }>(
    getApiConfig(),
    `query($id: ID!) { examAttempt(attemptId: $id) {
      ${ATTEMPT_FIELDS}
      questions { id prompt points position selectedOptionId isCorrect correctOptionId
        options { id label position } }
    } }`,
    { id: attemptId },
  );
  return data.examAttempt;
}

export async function getExamAttemptStatus(attemptId: string): Promise<ExamAttemptStatus> {
  const data = await gql<{ examAttemptStatus: ExamAttemptStatus }>(
    getApiConfig(),
    `query($id: ID!) { examAttemptStatus(attemptId: $id) { ${STATUS_FIELDS} } }`,
    { id: attemptId },
  );
  return data.examAttemptStatus;
}

export async function saveExamAnswer(
  attemptId: string,
  questionId: string,
  optionId: string | null,
): Promise<ExamSaveAnswerResult> {
  const data = await gql<{ saveExamAnswer: ExamSaveAnswerResult }>(
    getApiConfig(),
    `mutation($a: ID!, $q: ID!, $o: ID) { saveExamAnswer(attemptId: $a, questionId: $q, optionId: $o) {
      saved ${STATUS_FIELDS}
    } }`,
    { a: attemptId, q: questionId, o: optionId },
  );
  return data.saveExamAnswer;
}

export async function submitExamAttempt(attemptId: string): Promise<ExamAttemptStatus> {
  const data = await gql<{ submitExamAttempt: ExamAttemptStatus }>(
    getApiConfig(),
    `mutation($id: ID!) { submitExamAttempt(attemptId: $id) { ${STATUS_FIELDS} } }`,
    { id: attemptId },
  );
  return data.submitExamAttempt;
}

export async function recordExamProctorEvent(
  attemptId: string,
  eventType: ProctorEventType,
  opts?: { questionId?: string | null; clientTs?: string; detail?: string },
): Promise<ExamProctorResult> {
  const data = await gql<{ recordExamProctorEvent: ExamProctorResult }>(
    getApiConfig(),
    `mutation($a: ID!, $ev: String!, $q: ID, $cts: String, $d: String) {
      recordExamProctorEvent(attemptId: $a, eventType: $ev, questionId: $q, clientTs: $cts, detail: $d) {
        attemptId eventType counted violationCount maxViolations remainingWarnings autoSubmitted
        status remainingSeconds serverTime message
      }
    }`,
    {
      a: attemptId,
      ev: eventType,
      q: opts?.questionId ?? null,
      cts: opts?.clientTs ?? new Date().toISOString(),
      d: opts?.detail ?? null,
    },
  );
  return data.recordExamProctorEvent;
}

/** Kirim event terakhir via fetch keepalive (untuk pagehide / tab ditutup). */
export async function recordExamProctorEventKeepalive(
  attemptId: string,
  eventType: ProctorEventType,
  opts?: { questionId?: string | null; clientTs?: string; detail?: string },
): Promise<void> {
  try {
    const config = getApiConfig();
    const token = await getAccessToken(config);
    const query = `mutation($a: ID!, $ev: String!, $q: ID, $cts: String, $d: String) {
      recordExamProctorEvent(attemptId: $a, eventType: $ev, questionId: $q, clientTs: $cts, detail: $d) {
        counted violationCount status autoSubmitted
      }
    }`;
    await fetch(config.apiUrl, {
      method: 'POST',
      headers: {
        'content-type': 'application/json',
        ...(token ? { authorization: `Bearer ${token}` } : {}),
      },
      body: JSON.stringify({
        query,
        variables: {
          a: attemptId,
          ev: eventType,
          q: opts?.questionId ?? null,
          cts: opts?.clientTs ?? new Date().toISOString(),
          d: opts?.detail ?? null,
        },
      }),
      keepalive: true,
    });
  } catch {
    /* best-effort: pagehide tidak boleh throw */
  }
}

export { ApiError };
