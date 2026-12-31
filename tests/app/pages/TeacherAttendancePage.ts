import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

interface AttendanceContext {
  classId: string;
  date: string;
  slotId?: string;
  sessionId?: string;
}

/** Teacher app attendance input page (Framework7 SPA). */
export class TeacherAttendancePage extends BasePage {
  async open(context: AttendanceContext): Promise<void> {
    const params = new URLSearchParams({ classId: context.classId, date: context.date });
    if (context.slotId) params.set('slotId', context.slotId);
    if (context.sessionId) params.set('sessionId', context.sessionId);
    await this.goto(`${URLS.teacher}/attendance?${params.toString()}`);
    await this.page.locator('.att-card').first().waitFor({ state: 'visible', timeout: 30_000 });
    await this.waitMs(600);
  }

  studentCard(studentName: string) {
    return this.page.locator('.att-card').filter({ hasText: studentName }).first();
  }

  async setStatus(studentName: string, label: string): Promise<void> {
    const card = this.studentCard(studentName);
    await card.locator('.att-chip', { hasText: label }).first().click();
  }

  async fillNote(studentName: string, note: string): Promise<void> {
    await this.studentCard(studentName).locator('input.att-note').fill(note);
  }

  async hasReasonField(): Promise<boolean> {
    return (await this.page.locator('textarea.edu-field').count()) > 0;
  }

  async fillReason(reason: string): Promise<void> {
    await this.page.locator('textarea.edu-field').first().fill(reason);
  }

  async attachPhoto(studentName: string, filePath: string): Promise<void> {
    await this.studentCard(studentName).locator('input[type="file"]').setInputFiles(filePath);
    await this.waitMs(1500);
  }

  async attachmentThumbCount(studentName: string): Promise<number> {
    return this.studentCard(studentName).locator('.att-attach-thumb').count();
  }

  async submit(): Promise<void> {
    await this.page.locator('.edu-statusbar button, .edu-statusbar a.button').first().click();
  }

  async submitAndWaitSaved(): Promise<void> {
    await this.submit();
    await this.bodyIncludes('Presensi tersimpan.', 30_000);
  }

  async message(): Promise<string> {
    const banner = this.page.locator('.edu-banner').first();
    if ((await banner.count()) === 0) return '';
    return (await banner.innerText()).trim();
  }
}
