import { BasePage } from './BasePage';

/** Education app attendance detail page — subject, date, teacher, status, arrival, attachments, history. */
export class EducationAttendanceDetailPage extends BasePage {
  async waitLoaded(): Promise<void> {
    await this.page.locator('.sched-detail, .edu-empty').first().waitFor({ state: 'visible', timeout: 20_000 });
    await this.waitMs(300);
  }

  async title(): Promise<string> {
    return this.page.locator('.sched-detail-title').first().innerText();
  }

  async subtitle(): Promise<string> {
    return this.page.locator('.sched-detail-sub').first().innerText();
  }

  async field(label: string): Promise<string> {
    const row = this.page
      .locator('.sched-detail-list > div')
      .filter({ has: this.page.locator('dt', { hasText: new RegExp(`^${label}$`) }) })
      .first();
    return (await row.locator('dd').innerText()).trim();
  }

  async statusBadge(): Promise<string> {
    return (await this.page.locator('.sched-detail .edu-status-badge').first().innerText()).trim();
  }

  async attachmentCount(): Promise<number> {
    return this.page.locator('.att-attach-row img, .att-attach-row a').count();
  }

  timelineItems() {
    return this.page.locator('.edu-timeline-item');
  }

  async historyReasons(): Promise<string[]> {
    const items = this.page.locator('.edu-timeline-item');
    const count = await items.count();
    const out: string[] = [];
    for (let i = 0; i < count; i++) out.push((await items.nth(i).innerText()).trim());
    return out;
  }

  async isNotFound(): Promise<boolean> {
    const text = await this.bodyText();
    return text.includes('Presensi tidak ditemukan');
  }
}
