import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Admin users page — verifies the table renders after login. */
export class UsersPage extends BasePage {
  async open(): Promise<void> {
    await this.goto(`${URLS.client}/users`);
  }

  table() {
    return this.page.locator('table').first();
  }

  async waitForTable(): Promise<void> {
    await this.table().waitFor({ state: 'visible', timeout: 20_000 });
  }

  async bodyTextIncludes(text: string): Promise<boolean> {
    return this.bodyIncludes(text, 15_000);
  }
}
