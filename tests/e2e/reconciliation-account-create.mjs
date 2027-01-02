// 真实后端 + 真实前端：验证分析页内联创建来源账户并继续入账。
//   E2E_APP_URL=http://127.0.0.1:5174 node tests/e2e/reconciliation-account-create.mjs
import assert from 'node:assert/strict';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const repoRoot = path.resolve(fileURLToPath(new URL('.', import.meta.url)), '..', '..');
const appUrl = (process.env.E2E_APP_URL || 'http://127.0.0.1:5174').replace(/\/$/, '');
const fixture = path.join(repoRoot, 'testdata', 'reconciliation', 'fixtures', '招行储蓄卡_2026-12.pdf');
const username = `acctcreate${Date.now()}`;
const password = 'password123';

async function api(method, relativeUrl, { token, json } = {}) {
    const url = relativeUrl.startsWith('/api/') ? `${appUrl}${relativeUrl}` : `${appUrl}/api/v1/${relativeUrl}`;
    const headers = { 'X-Timezone-Offset': '480', 'Accept-Language': 'en-US' };
    if (token) {
        headers.Authorization = `Bearer ${token}`;
    }
    if (json !== undefined) {
        headers['Content-Type'] = 'application/json';
    }
    const response = await fetch(url, { method, headers, body: json !== undefined ? JSON.stringify(json) : undefined });
    const body = await response.json();
    if (!body.success) {
        throw new Error(`${method} ${relativeUrl} -> ${response.status} ${JSON.stringify(body).slice(0, 400)}`);
    }
    return body.result;
}

const register = await api('POST', '/api/register.json', {
    json: {
        username, email: `${username}@example.com`, nickname: 'account-create', password,
        language: 'en-US', defaultCurrency: 'CNY', firstDayOfWeek: 0,
        expenseAmountColor: 0, incomeAmountColor: 0,
        categories: [
            { name: 'Daily', type: 2, icon: '1', iconType: 0, color: '123456', comment: '', subCategories: [
                { name: 'Other', type: 2, icon: '1', iconType: 0, color: '123456', comment: '' },
            ] },
            { name: 'Income', type: 1, icon: '1', iconType: 0, color: '123456', comment: '', subCategories: [
                { name: 'Other', type: 1, icon: '1', iconType: 0, color: '123456', comment: '' },
            ] },
        ],
    },
});

const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH,
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
});
try {
    const context = await browser.newContext({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });
    const page = await context.newPage();
    await page.goto(`${appUrl}/desktop.html#/login`, { waitUntil: 'networkidle', timeout: 120000 });
    await page.locator('input[placeholder="Your username or email"]').fill(username);
    await page.locator('input[placeholder="Your password"]').fill(password);
    await page.getByRole('button', { name: 'Log In' }).click();
    await page.waitForFunction(() => !window.location.hash.startsWith('#/login'), null, { timeout: 60000 });

    await page.goto(`${appUrl}/desktop.html#/reconciliation?screen=import`, { waitUntil: 'networkidle', timeout: 120000 });
    await page.getByRole('heading', { name: 'Multi-source Import' }).waitFor({ timeout: 60000 });
    await page.locator('input[type=file]').setInputFiles(fixture);
    await page.getByRole('button', { name: 'Parse Files' }).click();
    await page.getByRole('heading', { name: 'Analyze And Confirm Accounts' }).waitFor({ timeout: 120000 });

    const accountInput = page.locator('.account-field input:not([type=hidden])').first();
    await accountInput.waitFor({ state: 'visible', timeout: 30000 });
    assert.equal(await accountInput.inputValue(), '', 'a source with no compatible account should start blank');
    assert.equal(await page.locator('.account-create-card').count(), 0, 'the creation card should not be open before typing');

    await accountInput.fill('新储蓄卡');
    await accountInput.press('Tab');
    await page.locator('.account-create-card').waitFor({ state: 'visible', timeout: 10000 });
    const card = page.locator('.account-create-card');
    const nameField = card.getByLabel('Account Name');
    assert.equal(await nameField.inputValue(), '新储蓄卡', 'the typed name should prefill the creation card');
    await nameField.fill('新储蓄卡改名');
    assert.equal(await card.locator('.v-select').count(), 3, 'account type, category and currency must be editable');

    const createResponsePromise = page.waitForResponse((response) => response.url().includes('/accounts/add.json'), { timeout: 60000 });
    await card.getByRole('button', { name: 'Create Account' }).click();
    const createResponse = await createResponsePromise;
    assert.equal(createResponse.status(), 200);
    await page.locator('.account-create-card').waitFor({ state: 'hidden', timeout: 10000 });
    await page.getByRole('heading', { name: 'Analyze And Confirm Accounts' }).waitFor({ timeout: 10000 });
    assert.equal(await accountInput.inputValue(), '新储蓄卡改名', 'the new account should be selected on the current row');

    await page.getByRole('button', { name: 'Confirm Accounts And Continue' }).click();
    await page.getByRole('heading', { name: 'Confirm Entry' }).waitFor({ timeout: 120000 });
    await page.getByText('Account Ownership Confirmed').waitFor({ timeout: 30000 });
    await page.getByText('新储蓄卡改名').first().waitFor({ timeout: 30000 });
    await page.getByRole('button', { name: /Confirm Import|Confirm Merge/ }).click();
    await page.getByRole('heading', { name: 'Selected Transactions Processed' }).waitFor({ timeout: 120000 });

    const accounts = await api('GET', 'accounts/list.json', { token: register.token });
    const created = accounts.find((account) => account.name === '新储蓄卡改名');
    assert.ok(created, 'the created account must be visible through the native account API');
    console.log('[account-create] PASSED', created.id);
} catch (error) {
    try {
        const pages = browser.contexts().flatMap((context) => context.pages());
        for (const page of pages) {
            console.error('[debug] url:', page.url());
            console.error('[debug] body:', (await page.locator('body').innerText().catch(() => '')).slice(0, 3000));
        }
    } catch {}
    throw error;
} finally {
    await browser.close();
}
