// 真实后端 + 真实前端（Vite 代理）的端到端验收：
//   E2E_APP_URL=http://127.0.0.1:5174 node tests/e2e/reconciliation-real.mjs
// 需要真实 Go 后端（enable_reconciliation / enable_reconciliation_write 已开启）与真实 App 开发服务器。
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const repoRoot = path.resolve(fileURLToPath(new URL('.', import.meta.url)), '..', '..');
const appUrl = (process.env.E2E_APP_URL || 'http://127.0.0.1:5174').replace(/\/$/, '');
const fixtureDir = path.join(repoRoot, 'testdata', 'reconciliation', 'fixtures');
const username = `recon${Date.now()}`;
console.log('[e2e] username', username);
const password = 'password123';
const fixturePeriod = '2026-12';

function log(step) {
    console.log(`[e2e] ${step}`);
}

async function api(method, relativeUrl, { token, json, form } = {}) {
    const url = relativeUrl.startsWith('/api/') ? `${appUrl}${relativeUrl}` : `${appUrl}/api/v1/${relativeUrl}`;
    const headers = { 'X-Timezone-Offset': '480', 'Accept-Language': 'zh-CN' };
    if (token) headers.Authorization = `Bearer ${token}`;
    if (json !== undefined) headers['Content-Type'] = 'application/json';
    const response = await fetch(url, {
        method,
        headers,
        body: json !== undefined ? JSON.stringify(json) : form,
    });
    const text = await response.text();
    let body;
    try { body = JSON.parse(text); } catch { body = text; }
    if (!body || body.success !== true) {
        throw new Error(`${method} ${relativeUrl} -> ${response.status} ${text.slice(0, 500)}`);
    }
    return body.result;
}

function category(name, type, subs) {
    const icon = '1';
    const color = '123456';
    return {
        name, type, icon, iconType: 0, color, comment: '',
        subCategories: subs.map((sub) => ({ name: sub, type, icon, iconType: 0, color, comment: '' })),
    };
}

async function seedUser() {
    log('seed user, accounts, categories and manual transactions through the real API');
    const register = await api('POST', '/api/register.json', {
        json: {
            username, email: `${username}@example.com`, nickname: '对账验收', password,
            language: 'zh-CN', defaultCurrency: 'CNY', firstDayOfWeek: 0,
            expenseAmountColor: 0, incomeAmountColor: 0,
            categories: [
                category('日常', 2, ['餐饮', '日用', '学习', '投资', '出行', '购物', '其他']),
                category('收入', 1, ['退款', '其他收入']),
                category('转账', 3, ['转账']),
            ],
        },
    });
    assert.ok(register.token, 'registration should return a token');
    const token = register.token;
    const balanceTime = Math.floor(Date.parse('2026-11-30T16:00:00Z') / 1000);
    async function addAccount(name, categoryId, balance) {
        await api('POST', 'accounts/add.json', {
            token,
            json: {
                name, category: categoryId, type: 1, icon: '1', iconType: 0,
                color: '123456', currency: 'CNY', balance,
                balanceTime: balance === '0' ? 0 : balanceTime,
                comment: '', creditCardStatementDate: 0, creditCardLimit: '',
            },
        });
    }
    await addAccount('招行储蓄卡', 2, '60000');
    await addAccount('微信零钱', 4, '0');
    await addAccount('支付宝余额', 4, '0');
    await addAccount('招行信用卡', 3, '0');
    await addAccount('天天基金', 7, '0');
    const accounts = await api('GET', 'accounts/list.json', { token });
    const accountIdByName = Object.fromEntries(accounts.map((account) => [account.name, account.id]));
    const categoryMap = await api('GET', 'transaction/categories/list.json', { token });
    const categoryIdByName = {};
    const visit = (item) => {
        if (!item) return;
        for (const child of item.subCategories || []) visit(child);
        if (item.parentId && item.parentId !== '0') categoryIdByName[item.name] = item.id;
    };
    for (const list of Object.values(categoryMap)) {
        for (const item of list || []) visit(item);
    }
    async function addTransaction({ type, categoryName, time, accountName, amount, comment }) {
        await api('POST', 'transactions/add.json', {
            token,
            json: {
                type,
                categoryId: categoryIdByName[categoryName],
                time: Math.floor(Date.parse(time) / 1000),
                utcOffset: 480,
                sourceAccountId: accountIdByName[accountName],
                sourceAmount: amount,
                destinationAccountId: '0',
                destinationAmount: 0,
                comment, tagIds: [], pictureIds: [],
            },
        });
    }
    await addTransaction({ type: 3, categoryName: '餐饮', time: '2026-12-15T04:00:00Z', accountName: '微信零钱', amount: 2200, comment: '巷口面馆 工作午餐' });
    await addTransaction({ type: 3, categoryName: '学习', time: '2026-12-08T02:00:00Z', accountName: '支付宝余额', amount: 1600, comment: '山间书店 图书' });
    return { token, accountIdByName };
}

async function login(page) {
    await page.goto(`${appUrl}/desktop.html#/login`, { waitUntil: 'networkidle', timeout: 120000 });
    await page.locator('input[placeholder="Your username or email"]').waitFor({ state: 'visible', timeout: 60000 });
    await page.locator('input[placeholder="Your username or email"]').fill(username);
    await page.locator('input[placeholder="Your password"]').fill(password);
    await page.getByRole('button', { name: 'Log In' }).click();
    await page.waitForFunction(() => !window.location.hash.startsWith('#/login'), null, { timeout: 60000 });
}

async function openWorkspace(page, screen) {
    await page.goto(`${appUrl}/desktop.html#/reconciliation?screen=${screen}`, { waitUntil: 'networkidle', timeout: 120000 });
    await page.locator('.reconciliation-workspace h1').first().waitFor({ state: 'visible', timeout: 60000 });
}

async function clickNav(page, label) {
    await page.locator('.reconciliation-nav a', { hasText: label }).first().click();
    await page.waitForTimeout(500);
}

async function selectWorkspacePeriod(page, period) {
    const input = page.locator('.recon-period-bar input[type=month]').first();
    await input.waitFor({ state: 'visible', timeout: 60000 });
    if ((await input.inputValue()) === period) {
        return;
    }
    const response = page.waitForResponse((item) => item.url().includes('/reconciliation/rows.json?period=')
        && item.url().includes(`period=${period}`), { timeout: 60000 });
    await input.fill(period);
    await response;
}

function shiftPeriod(period, delta) {
    let [year, month] = period.split('-').map(Number);
    month += delta;
    while (month > 12) {
        month -= 12;
        year += 1;
    }
    while (month < 1) {
        month += 12;
        year -= 1;
    }
    return `${year}-${String(month).padStart(2, '0')}`;
}

async function main() {
    const { token, accountIdByName } = await seedUser();
    const candidates = [
        process.env.CHROMIUM_PATH,
        '/usr/bin/chromium',
        '/usr/bin/chromium-browser',
        '/usr/bin/google-chrome',
        '/usr/bin/google-chrome-stable',
        '/opt/google/chrome/chrome',
    ].filter(Boolean);
    const executablePath = candidates.find((item) => fs.existsSync(item));
    const browser = await chromium.launch({
        ...(executablePath ? { executablePath } : {}),
        headless: true,
        args: ['--no-sandbox', '--disable-gpu'],
    });
    try {
        const context = await browser.newContext({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });
        const page = await context.newPage();
        page.on('pageerror', (error) => console.error('[pageerror]', error.message));
        page.on('response', (response) => {
            if (response.url().includes('/reconciliation/') && response.status() >= 400) {
                console.error('[http]', response.status(), response.url());
            }
        });

        log('login through the real UI');
        await login(page);

        log('open multi-source import page');
        await openWorkspace(page, 'import');
        await page.getByRole('heading', { name: 'Multi-source Import' }).waitFor({ timeout: 60000 });

        const fixtures = [
            '招行储蓄卡_2026-12.pdf',
            '招行信用卡_2026-12.pdf',
            '微信支付_2026-12.xlsx',
            '支付宝_2026-12.csv',
        ];
        await page.locator('input[type=file]').setInputFiles(fixtures.map((name) => path.join(fixtureDir, name)));
        await page.getByText('招行储蓄卡_2026-12.pdf').first().waitFor({ timeout: 15000 });

        log('parse files and verify the real preview');
        const previewPromise = page.waitForResponse((response) => response.url().includes('/reconciliation/batches/preview.json'), { timeout: 120000 });
        await page.getByRole('button', { name: 'Parse Files' }).click();
        await page.getByRole('heading', { name: 'Analyze And Confirm Accounts' }).waitFor({ timeout: 120000 });
        const previewResponse = await previewPromise;
        const preview = (await previewResponse.json()).result;
        assert.equal(preview.counts.new, 6, 'preview should contain 6 new events');
        assert.equal(preview.counts.merge, 1, 'preview should contain 1 merge event');
        assert.equal(preview.counts.question, 2, 'preview should contain 2 question events');
        assert.equal(preview.counts.ignore, 1, 'preview should contain 1 ignore event');
        assert.equal(preview.files.length, 4, 'preview should list all four source files');
        assert.ok(preview.coverage.cells.some((cell) => cell.status === 'partial'), 'coverage must come from parsed date evidence, not auto-complete');
        const bodyText = await page.locator('body').innerText();
        for (const expected of ['招行储蓄卡_2026-12.pdf', '微信支付_2026-12.xlsx']) {
            assert.ok(bodyText.includes(expected), `analysis should display ${expected}`);
        }

        log('modify the parsed flow ranges and confirm source accounts');
        for (const file of preview.files.filter((item) => item.status === 'ok')) {
            const labelName = file.name || file.fileId;
            await page.getByLabel(`Start Date ${labelName}`).fill('2026-12-01');
            await page.getByLabel(`End Date ${labelName}`).fill('2026-12-31');
        }
        const confirmResponsePromise = page.waitForResponse((response) => response.url().includes('/reconciliation/batches/confirm_accounts.json'), { timeout: 120000 });
        await page.getByRole('button', { name: 'Confirm Accounts And Continue' }).click();
        const confirmResponse = await confirmResponsePromise;
        const confirmedPreview = (await confirmResponse.json()).result;
        await page.getByRole('heading', { name: 'Confirm Entry' }).waitFor({ timeout: 120000 });
        const entryBodyText = await page.locator('body').innerText();
        for (const expected of ['青禾百货', 'Question 2', 'Ignore 1']) {
            assert.ok(entryBodyText.includes(expected), `entry preview should display ${expected}`);
        }
        const bankFundedEvent = (confirmedPreview.events || []).find((event) => event.source === 'wechat'
            && event.accountId === accountIdByName['招行储蓄卡']);
        assert.ok(bankFundedEvent, 'confirmed preview should include a bank-funded WeChat event');
        const entryRows = await page.locator('table tbody tr').allInnerTexts();
        const bankFundedRow = entryRows.find((text) => text.includes(bankFundedEvent.name || bankFundedEvent.description)
            && text.includes('招行储蓄卡'));
        assert.ok(bankFundedRow, 'entry preview account column should show the actual funding bank account');
        assert.ok(!bankFundedRow.includes('微信零钱'), 'bank-funded WeChat entry must not post to the wallet account');

        log('confirm import and observe the commit request carries the modified range');
        const commitRequestPromise = page.waitForRequest((request) => request.url().includes('/reconciliation/batches/commit.json'), { timeout: 60000 });
        await page.getByRole('button', { name: /Confirm Import|Confirm Merge/ }).click();
        const commitRequest = await commitRequestPromise;
        const commitBody = JSON.parse(commitRequest.postData() || '{}');
        const savingsPreview = preview.files.find((file) => file.name === '招行储蓄卡_2026-12.pdf');
        assert.ok(savingsPreview, 'preview should include the savings file');
        const savingsRange = (commitBody.fileRanges || []).find((item) => item.fileId === savingsPreview.fileId);
        assert.ok(savingsRange, 'commit request should include the savings file range');
        assert.equal(savingsRange.start, '2026-12-01');
        assert.equal(savingsRange.end, '2026-12-31');
        const committedRanges = new Map((commitBody.fileRanges || []).map((item) => [item.fileId, item]));
        for (const file of preview.files.filter((item) => item.status === 'ok')) {
            const range = committedRanges.get(file.fileId);
            assert.ok(range, `commit request should include range for ${file.name}`);
            assert.equal(range.start, '2026-12-01');
            assert.equal(range.end, '2026-12-31');
        }
        await page.getByRole('heading', { name: 'Selected Transactions Processed' }).waitFor({ timeout: 120000 });

        log('read back transactions, pending review, accounts and batches in the workspace');
        await clickNav(page, 'Transactions');
        await selectWorkspacePeriod(page, fixturePeriod);
        await page.getByText('青禾百货-储蓄卡出资').first().waitFor({ timeout: 30000 });
        await clickNav(page, 'Pending Review');
        await page.getByText('Fix By Statement').first().waitFor({ timeout: 30000 });
        await page.getByText('¥2.00').first().waitFor({ timeout: 30000 });
        await clickNav(page, 'Accounts');
        await page.getByText('455.00').first().waitFor({ timeout: 30000 });
        await clickNav(page, 'Import Batches');
        await page.getByText('招行储蓄卡_2026-12.pdf').first().waitFor({ timeout: 30000 });

        log('read back native transaction and account pages');
        const nativeTransactionPage = await context.newPage();
        await nativeTransactionPage.goto(`${appUrl}/desktop.html#/transaction/list`, { waitUntil: 'networkidle', timeout: 120000 });
        await nativeTransactionPage.getByText('青禾百货-储蓄卡出资').first().waitFor({ timeout: 60000 });
        await nativeTransactionPage.close();
        const nativeAccountPage = await context.newPage();
        await nativeAccountPage.goto(`${appUrl}/desktop.html#/account/list`, { waitUntil: 'networkidle', timeout: 120000 });
        await nativeAccountPage.getByText('Checking Account', { exact: true }).first().click();
        await nativeAccountPage.getByText('招行储蓄卡').first().waitFor({ timeout: 60000 });
        await nativeAccountPage.close();

        log('verify statement, coverage and native ledger readback through the real API');
        const statements = await api('GET', 'reconciliation/statements.json', { token });
        const savingsStatement = statements.statement.find((item) => item.accountIndex === 0);
        assert.equal(savingsStatement.net, -14500);
        assert.equal(savingsStatement.current, 45500);
        assert.equal(savingsStatement.anchor, null);
        const coverage = await api('GET', 'reconciliation/coverage.json', { token });
        for (const item of coverage.coverage) assert.deepEqual(item.gaps, [], `${item.name} should be fully covered`);
        const review = await api('GET', 'reconciliation/review.json', { token });
        assert.equal(review.review.conflict.pending, true);
        assert.equal(review.review.conflict.handAmount, -1600);
        assert.equal(review.review.conflict.billAmount, -1800);
        assert.equal(review.review.conflict.diff, 200);
        const nativeAccounts = await api('GET', 'accounts/list.json', { token });
        const balances = Object.fromEntries(nativeAccounts.map((account) => [account.name, account.balance]));
        assert.equal(balances['招行储蓄卡'], '45500');
        assert.equal(balances['微信零钱'], '-2200');
        assert.equal(balances['支付宝余额'], '-1600');
        assert.equal(balances['招行信用卡'], '-9000');
        assert.equal(balances['天天基金'], '8000');

        log('verify historical period readback directly through the real API');
        const currentMeta = await api('GET', `reconciliation/meta.json?period=${fixturePeriod}`, { token });
        const currentPeriod = currentMeta.period;
        assert.equal(currentPeriod, fixturePeriod);
        const previousPeriod = shiftPeriod(currentPeriod, -1);
        const currentRows = await api('GET', `reconciliation/rows.json?period=${currentPeriod}`, { token });
        const previousRows = await api('GET', `reconciliation/rows.json?period=${previousPeriod}`, { token });
        assert.equal(currentRows.rows.length, 9, 'fixture period should return all December rows');
        assert.equal(previousRows.rows.length, 0, 'previous period should not leak current-month rows');
        const previousMeta = await api('GET', `reconciliation/meta.json?period=${previousPeriod}`, { token });
        assert.equal(previousMeta.period, previousPeriod);
        const previousCoverage = await api('GET', `reconciliation/coverage.json?period=${previousPeriod}`, { token });
        for (const item of previousCoverage.coverage) {
            assert.notDeepEqual(item.gaps, [], `${item.name} should have gaps in ${previousPeriod}`);
        }
        const currentStats = await api('GET', `reconciliation/stats.json?period=${currentPeriod}`, { token });
        const previousStats = await api('GET', `reconciliation/stats.json?period=${previousPeriod}`, { token });
        assert.equal(previousStats.stats.dailyTotal, 0, 'previous period should have no expenses');
        const rangeStats = await api('GET', `reconciliation/stats.json?start_period=${previousPeriod}&end_period=${currentPeriod}`, { token });
        assert.equal(rangeStats.stats.dailyTotal, currentStats.stats.dailyTotal, 'empty leading month should not change the range total');

        log('browse historical periods and use the statistics range picker in the real UI');
        await clickNav(page, 'Transactions');
        const periodInput = page.locator('.recon-period-bar input[type=month]').first();
        await periodInput.waitFor({ timeout: 30000 });
        await selectWorkspacePeriod(page, currentPeriod);
        assert.equal(await periodInput.inputValue(), currentPeriod);
        const previousRequest = page.waitForResponse((response) => response.url().includes('/reconciliation/rows.json?period=')
            && response.url().includes(`period=${previousPeriod}`), { timeout: 30000 });
        await page.getByRole('button', { name: 'Previous Period' }).click();
        await previousRequest;
        await page.getByText('No Posted Records In This Account This Month').first().waitFor({ timeout: 30000 });
        assert.equal(await periodInput.inputValue(), previousPeriod);
        const nextRequest = page.waitForResponse((response) => response.url().includes('/reconciliation/rows.json?period=')
            && response.url().includes(`period=${currentPeriod}`), { timeout: 30000 });
        await page.getByRole('button', { name: 'Next Period' }).click();
        await nextRequest;
        await page.getByText('青禾百货-储蓄卡出资').first().waitFor({ timeout: 30000 });
        assert.equal(await periodInput.inputValue(), currentPeriod);

        await clickNav(page, 'Statistics');
        await page.getByRole('heading', { name: 'Statistics Analysis' }).waitFor({ timeout: 30000 });
        const rangeToggle = page.getByRole('button', { name: 'Range', exact: true });
        await rangeToggle.click();
        await page.locator('input[type=month][aria-label="Start Period"]').waitFor({ timeout: 30000 });
        await page.locator('input[type=month][aria-label="Start Period"]').fill(previousPeriod);
        await page.locator('input[type=month][aria-label="End Period"]').fill(currentPeriod);
        const rangeRequest = page.waitForResponse((response) => response.url().includes('/reconciliation/stats.json?')
            && response.url().includes(`start_period=${previousPeriod}`)
            && response.url().includes(`end_period=${currentPeriod}`), { timeout: 30000 });
        await page.getByRole('button', { name: 'Apply', exact: true }).click();
        const rangeResponse = await rangeRequest;
        const rangeResult = await rangeResponse.json();
        assert.equal(rangeResult.result.stats.dailyTotal, currentStats.stats.dailyTotal);
        const statsBody = await page.locator('body').innerText();
        assert.ok(statsBody.includes(`${previousPeriod} ~ ${currentPeriod}`), 'statistics should show the selected period range');
        assert.ok(statsBody.includes(`¥${(currentStats.stats.dailyTotal / 100).toFixed(2)}`), 'statistics should show the real backend total');

        log('log out (new browser context) and log in again, then verify persistence');
        await context.close();
        const context2 = await browser.newContext({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });
        const page2 = await context2.newPage();
        await login(page2);
        await openWorkspace(page2, 'transactions');
        await selectWorkspacePeriod(page2, fixturePeriod);
        await page2.getByText('青禾百货-储蓄卡出资').first().waitFor({ timeout: 60000 });
        await clickNav(page2, 'Accounts');
        await page2.getByText('455.00').first().waitFor({ timeout: 60000 });
        await context2.close();

        log('E2E PASSED');
    } catch (error) {
        try {
            const pages = browser.contexts().flatMap((context) => context.pages());
            for (const page of pages) {
                const text = await page.locator('body').innerText().catch(() => '');
                console.error('[debug] url:', page.url(), '\n[debug] body:', text.slice(0, 1500));
            }
        } catch {}
        throw error;
    } finally {
        await browser.close();
    }
}

main().catch((error) => {
    console.error(error);
    process.exit(1);
});
