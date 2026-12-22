# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: portal-smoke.spec.ts >> operator login dan membuka ringkasan sekolah
- Location: e2e/portal-smoke.spec.ts:4:1

# Error details

```
TimeoutError: page.waitForURL: Timeout 20000ms exceeded.
=========================== logs ===========================
waiting for navigation to "/admin" until "load"
  navigated to "http://127.0.0.1:4322/admin/login"
  navigated to "http://127.0.0.1:4322/admin/login"
============================================================
```

# Page snapshot

```yaml
- generic [ref=f1e1]:
  - main [ref=f1e4]:
    - generic [ref=f1e6]:
      - generic [ref=f1e7]:
        - generic [ref=f1e8]: Edulink Platform
        - heading "Sign in" [level=1] [ref=f1e9]
      - generic [ref=f1e13]:
        - generic [ref=f1e17]:
          - generic [ref=f1e20]:
            - generic [ref=f1e24]:
              - text: Email address
              - superscript [ref=f1e25]: "*"
            - textbox "Email address*" [active] [required] [ref=f1e29]
          - generic [ref=f1e32]:
            - generic [ref=f1e34]:
              - generic [ref=f1e36]:
                - text: Password
                - superscript [ref=f1e37]: "*"
              - link "Forgot password?" [ref=f1e42] [cursor=pointer]:
                - /url: /admin/password-reset/request
            - generic [ref=f1e45]:
              - textbox "Password*" [required] [ref=f1e47]
              - button "Show password" [ref=f1e50] [cursor=pointer]
          - generic [ref=f1e59]:
            - checkbox "Remember me" [ref=f1e60]
            - generic [ref=f1e61]: Remember me
          - generic [ref=f1e62]: atau lanjutkan dengan
          - link "Masuk dengan Google" [ref=f1e69] [cursor=pointer]:
            - /url: /auth/google
        - button "Sign in" [ref=f1e75] [cursor=pointer]
  - generic:
    - status
```

# Test source

```ts
  1  | import { expect, test } from '@playwright/test';
  2  | 
  3  | /** Smoke E2E portal SaaS: login operator → daftar sekolah → ringkasan sekolah. */
  4  | test('operator login dan membuka ringkasan sekolah', async ({ page }) => {
  5  |   await page.goto('/admin/login');
  6  |   await page.locator('input[type="email"]').fill('operator@edulink.id');
  7  |   await page.locator('input[type="password"]').fill('password');
  8  |   await page.getByRole('button', { name: /Sign in/i }).click();
> 9  |   await page.waitForURL('/admin', { timeout: 20_000 });
     |              ^ TimeoutError: page.waitForURL: Timeout 20000ms exceeded.
  10 | 
  11 |   await page.goto('/admin/tenants');
  12 |   await page.locator('table tbody tr').first().waitFor({ timeout: 20_000 });
  13 |   await expect(page.locator('table tbody tr').first()).toContainText(/Siap dipakai|Menunggu admin sekolah|Dihentikan sementara/, { timeout: 20_000 });
  14 | 
  15 |   await page.locator('table tbody tr').first().locator('a').first().click();
  16 |   await page.waitForURL(/\/admin\/tenants\//, { timeout: 20_000 });
  17 |   await expect(page.getByText('Ringkasan Sekolah')).toBeVisible();
  18 |   await expect(page.getByText('Jumlah Guru')).toBeVisible();
  19 | });
  20 | 
```