// 待核中心与时间选择器桌面回归（真实后端 + 真实前端 Vite）：
//   E2E_APP_URL=http://127.0.0.1:18100 node tests/e2e/reconciliation-review-center-layout.mjs
//   视觉基线确认后更新：UPDATE_VISUAL_BASELINES=1 E2E_APP_URL=... node tests/e2e/reconciliation-review-center-layout.mjs
//   浏览器可用 E2E_CHROMIUM_PATH 指定；未指定时自动探测 Playwright / 系统 Chromium。
//
// 覆盖：
// - 待核中心一屏高度，不产生页面级纵向滚动
// - 待核中心内容占满工作区（不复用 1280px 居中容器）
// - 左侧事件列表独立滚动；右侧详情独立滚动
// - 底部操作栏始终可见，不随详情滚动消失
// - 列表行不展示“详情”按钮，点击整行进入详情
// - 默认选中第一行详情
// - 三个搜索控件保留且可搜索
// - 账单凭证弹窗结构与标题
// - 待核中心无时间筛选，待分类展示全期间数据与完整日期
// - 账户对账单与账单覆盖的标题行时间选择器、月度菜单、自定义月份与刷新
// - 固定视口截图基线与像素回归
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const repoRoot = path.resolve(fileURLToPath(new URL('.', import.meta.url)), '..', '..');
const visualBaselineRoot = path.join(repoRoot, 'tests', 'e2e', 'visual-baselines');
const visualDiffRatioLimit = 0.01;
const visualChannelThreshold = 16;
const appUrl = (process.env.E2E_APP_URL || 'http://127.0.0.1:18100').replace(/\/$/, '');
const username = `reviewlayout${Date.now()}`;
const password = 'password123';
const viewport = { width: 1902, height: 979 };

async function compareImages(browser, expectedBuffer, actualBuffer) {
    const page = await browser.newPage();
    try {
        return await page.evaluate(async ({ expected, actual, threshold }) => {
            const load = (base64) => new Promise((resolve, reject) => {
                const image = new Image();
                image.onload = () => resolve(image);
                image.onerror = () => reject(new Error('PNG decode failed'));
                image.src = `data:image/png;base64,${base64}`;
            });
            const [expectedImage, actualImage] = await Promise.all([load(expected), load(actual)]);
            if (expectedImage.width !== actualImage.width || expectedImage.height !== actualImage.height) {
                return {
                    sizeMismatch: true,
                    expectedWidth: expectedImage.width,
                    expectedHeight: expectedImage.height,
                    actualWidth: actualImage.width,
                    actualHeight: actualImage.height,
                    diffPixels: 0,
                    totalPixels: 0,
                    maxDelta: 0,
                };
            }
            const canvas = document.createElement('canvas');
            canvas.width = expectedImage.width;
            canvas.height = expectedImage.height;
            const context = canvas.getContext('2d', { willReadFrequently: true });
            context.drawImage(expectedImage, 0, 0);
            const expectedData = context.getImageData(0, 0, canvas.width, canvas.height).data;
            context.clearRect(0, 0, canvas.width, canvas.height);
            context.drawImage(actualImage, 0, 0);
            const actualData = context.getImageData(0, 0, canvas.width, canvas.height).data;

            let diffPixels = 0;
            let maxDelta = 0;
            for (let i = 0; i < expectedData.length; i += 4) {
                const delta = Math.max(
                    Math.abs(expectedData[i] - actualData[i]),
                    Math.abs(expectedData[i + 1] - actualData[i + 1]),
                    Math.abs(expectedData[i + 2] - actualData[i + 2]),
                    Math.abs(expectedData[i + 3] - actualData[i + 3]),
                );
                if (delta > maxDelta) {
                    maxDelta = delta;
                }
                if (delta > threshold) {
                    diffPixels++;
                }
            }
            return {
                sizeMismatch: false,
                expectedWidth: expectedImage.width,
                expectedHeight: expectedImage.height,
                actualWidth: actualImage.width,
                actualHeight: actualImage.height,
                diffPixels,
                totalPixels: expectedData.length / 4,
                maxDelta,
            };
        }, {
            expected: expectedBuffer.toString('base64'),
            actual: actualBuffer.toString('base64'),
            threshold: visualChannelThreshold,
        });
    } finally {
        await page.close();
    }
}

async function captureVisualBaseline(browser, locator, name, baselineGroup = 'review-center') {
    const baselineDir = path.join(visualBaselineRoot, baselineGroup);
    const baselinePath = path.join(baselineDir, `${name}.png`);
    const actualBuffer = await locator.screenshot({ animations: 'disabled', caret: 'hide' });

    if (process.env.UPDATE_VISUAL_BASELINES === '1') {
        fs.mkdirSync(baselineDir, { recursive: true });
        fs.writeFileSync(baselinePath, actualBuffer);
        console.log(`[visual] updated baseline: ${baselinePath}`);
        return;
    }

    if (!fs.existsSync(baselinePath)) {
        throw new Error(`Visual baseline missing: ${baselinePath}. Run with UPDATE_VISUAL_BASELINES=1 after visual confirmation.`);
    }

    const expectedBuffer = fs.readFileSync(baselinePath);
    const stats = await compareImages(browser, expectedBuffer, actualBuffer);
    if (stats.sizeMismatch) {
        const actualPath = path.join(os.tmpdir(), `${name}-actual-${Date.now()}.png`);
        fs.writeFileSync(actualPath, actualBuffer);
        throw new Error(
            `Visual baseline size mismatch for ${name}: expected ${stats.expectedWidth}x${stats.expectedHeight}, `
            + `actual ${stats.actualWidth}x${stats.actualHeight}; actual screenshot: ${actualPath}`,
        );
    }

    const diffRatio = stats.totalPixels > 0 ? stats.diffPixels / stats.totalPixels : 0;
    console.log(
        `[visual] ${name}: diff=${stats.diffPixels}/${stats.totalPixels} `
        + `(${(diffRatio * 100).toFixed(3)}%), maxDelta=${stats.maxDelta}, threshold=${visualDiffRatioLimit * 100}%`,
    );
    if (diffRatio > visualDiffRatioLimit) {
        const actualPath = path.join(os.tmpdir(), `${name}-actual-${Date.now()}.png`);
        fs.writeFileSync(actualPath, actualBuffer);
        throw new Error(
            `Visual baseline mismatch for ${name}: ${(diffRatio * 100).toFixed(3)}% pixels differ `
            + `(limit ${visualDiffRatioLimit * 100}%, maxDelta ${stats.maxDelta}); actual screenshot: ${actualPath}`,
        );
    }
}

function category(name, type, subs) {
    const icon = '1';
    const color = '123456';
    return {
        name, type, icon, iconType: 0, color, comment: '',
        subCategories: subs.map((sub) => ({ name: sub, type, icon, iconType: 0, color, comment: '' })),
    };
}

async function api(method, relativeUrl, { token, json, form } = {}) {
    const url = relativeUrl.startsWith('/api/') ? `${appUrl}${relativeUrl}` : `${appUrl}/api/v1/${relativeUrl}`;
    const headers = { 'X-Timezone-Offset': '480', 'Accept-Language': 'zh-CN' };
    if (token) {
        headers.Authorization = `Bearer ${token}`;
    }
    if (json !== undefined) {
        headers['Content-Type'] = 'application/json';
    }
    const response = await fetch(url, {
        method,
        headers,
        body: json !== undefined ? JSON.stringify(json) : form,
    });
    const text = await response.text();
    let body;
    try {
        body = JSON.parse(text);
    } catch {
        body = text;
    }
    if (!body || body.success !== true) {
        throw new Error(`${method} ${relativeUrl} -> ${response.status} ${text.slice(0, 500)}`);
    }
    return body.result;
}

async function seedReviewCenterUser() {
    const register = await api('POST', '/api/register.json', {
        json: {
            username,
            email: `${username}@example.com`,
            nickname: '待核布局验收',
            password,
            language: 'zh-CN',
            defaultCurrency: 'CNY',
            firstDayOfWeek: 0,
            expenseAmountColor: 0,
            incomeAmountColor: 0,
            categories: [
                category('日常', 2, ['餐饮', '日用', '学习', '投资', '出行', '购物', '其他', '待分类']),
                category('收入', 1, ['退款', '其他收入']),
                category('转账', 3, ['转账']),
            ],
        },
    });
    const token = register.token;
    const balanceTime = Math.floor(Date.parse('2026-11-30T16:00:00Z') / 1000);

    async function addAccount(name, accountCategory, balance) {
        await api('POST', 'accounts/add.json', {
            token,
            json: {
                name, category: accountCategory, type: 1, icon: '1', iconType: 0, color: '123456',
                currency: 'CNY', balance, balanceTime: balance === '0' ? 0 : balanceTime,
                comment: '', creditCardStatementDate: 0, creditCardLimit: '',
            },
        });
    }

    await addAccount('招行储蓄卡', 2, '60000');
    await addAccount('支付宝余额', 4, '0');
    await addAccount('朝朝宝', 7, '0');
    await addAccount('朝朝盈 2 号', 7, '0');
    const accounts = await api('GET', 'accounts/list.json', { token });
    const batch = await api('POST', 'reconciliation/batches/create.json', { token, json: {} });

    let csv = 'date,description,amount\n';
    for (let i = 1; i <= 25; i++) {
        const day = String(i).padStart(2, '0');
        csv += `2026-11-${day},滴滴出行行程${i},-20.00\n`;
    }
    csv += '2026-12-01,滴滴出行退款,17.90\n';
    for (let i = 1; i <= 39; i++) {
        const day = String(((i - 1) % 28) + 1).padStart(2, '0');
        const month = String((Math.floor((i - 1) / 28) % 12) + 1).padStart(2, '0');
        csv += `2025-${month}-${day},微信红包退款${i},${i}.00\n`;
    }

    const form = new FormData();
    form.append('batchId', batch.batchId);
    form.append('fileId', 'layout-savings');
    form.append('kind', 'savings');
    form.append('name', 'layout-savings.csv');
    form.append('file', new Blob([csv], { type: 'text/csv' }), 'layout-savings.csv');
    await api('POST', 'reconciliation/batches/upload.json', { token, form });
    await api('POST', 'reconciliation/batches/analyze.json', {
        token,
        json: {
            batchId: batch.batchId,
            fileIds: ['layout-savings'],
            accountIds: accounts.map((account) => account.id),
        },
    });

    // 25 个可提交原交易 + 1 个退款多候选存疑事件 + 39 个退款未找到原交易存疑事件。
    const review = await api('GET', 'reconciliation/review.json?period=2026-12', { token });
    assert.equal(review.review.todo.length, 40, 'seed should create 40 pending review events');
    return { token };
}

async function seedPostedUncategorizedTransactions(token) {
    const accounts = await api('GET', 'accounts/list.json', { token });
    const savings = accounts.find((account) => account.name === '招行储蓄卡');
    assert.ok(savings, 'savings account should exist for posted uncategorized seed');
    const categoryMap = await api('GET', 'transaction/categories/list.json', { token });
    let uncategorizedId = '';
    const visit = (item) => {
        for (const child of item.subCategories || []) {
            visit(child);
        }
        if (item.parentId && item.parentId !== '0' && item.name === '待分类') {
            uncategorizedId = item.id;
        }
    };
    for (const list of Object.values(categoryMap)) {
        for (const item of list || []) {
            visit(item);
        }
    }
    assert.ok(uncategorizedId, 'uncategorized category should exist for posted transactions');
    async function addTransaction(time, amount, comment) {
        await api('POST', 'transactions/add.json', {
            token,
            json: {
                type: 3,
                categoryId: uncategorizedId,
                time: Math.floor(Date.parse(time) / 1000),
                utcOffset: 480,
                sourceAccountId: savings.id,
                sourceAmount: amount,
                destinationAccountId: '0',
                destinationAmount: 0,
                comment,
                tagIds: [],
                pictureIds: [],
            },
        });
    }
    await addTransaction('2026-12-21T04:00:00Z', 2600, '咖啡店 消费');
    await addTransaction('2027-01-15T04:00:00Z', 1800, '便利店 购物');
    return savings.id;
}

async function login(page) {
    await page.goto(`${appUrl}/desktop.html#/login`, { waitUntil: 'networkidle', timeout: 120000 });
    await page.locator('input[placeholder="你的用户名或注册邮箱"]').fill(username);
    await page.locator('input[placeholder="你的密码"]').fill(password);
    await page.getByRole('button', { name: '登录' }).click();
    await page.waitForFunction(() => !window.location.hash.startsWith('#/login'), null, { timeout: 60000 });
}

async function openFreshWorkspace(hash) {
    await page.goto(`${appUrl}/desktop.html?refresh=${Date.now()}${hash}`, { waitUntil: 'domcontentloaded', timeout: 120000 });
}

function shiftPeriod(period, delta) {
    const match = /^(\d{4})-(\d{2})$/.exec(period || '');
    if (!match) {
        return period;
    }
    let year = Number(match[1]);
    let month = Number(match[2]) + delta;
    while (month > 12) {
        month -= 12;
        year++;
    }
    while (month < 1) {
        month += 12;
        year--;
    }
    return `${year}-${String(month).padStart(2, '0')}`;
}

async function readPeriodSelectorState() {
    return page.evaluate(() => {
        const workspace = document.querySelector('.reconciliation-workspace');
        const title = workspace?.querySelector('.recon-title');
        const selector = title?.querySelector('.recon-period-selector');
        const buttons = Array.from(selector?.querySelectorAll('.v-btn-group button') || []);
        const refresh = selector?.querySelector('button[aria-label="刷新"]');
        const periodMatch = title?.querySelector('.recon-muted')?.textContent?.match(/\d{4}-\d{2}/);
        return {
            title: title?.querySelector('h1')?.textContent?.trim() || '',
            workspacePeriodBar: !!workspace?.querySelector('.recon-period-bar'),
            selectorInTitle: !!selector,
            groupButtonCount: buttons.length,
            buttonLabels: buttons.map((button) => button.textContent?.trim() || ''),
            arrowClasses: buttons.map((button) => button.className),
            refreshExists: !!refresh,
            period: periodMatch ? periodMatch[0] : '',
        };
    });
}

async function openPeriodMenu() {
    await page.locator('.recon-period-selector .v-btn-group button').nth(1).click();
    const menu = page.locator('.v-overlay__content .v-list').last();
    await menu.waitFor({ state: 'visible', timeout: 10000 });
    return menu;
}

async function waitForDisplayedPeriod(period) {
    await page.waitForFunction((expected) => {
        const title = document.querySelector('.reconciliation-workspace .recon-title .recon-muted');
        return title?.textContent?.includes(expected);
    }, period, { timeout: 15000 });
}

async function openReviewCenter(page) {
    await page.goto(`${appUrl}/desktop.html#/reconciliation?screen=review`, { waitUntil: 'networkidle', timeout: 120000 });
    await page.locator('.review-center').waitFor({ state: 'visible', timeout: 60000 });
    await page.locator('.review-center .v-tab').nth(1).click();
    await page.locator('.review-center .review-item').first().waitFor({ state: 'visible', timeout: 60000 });
    await page.locator('.review-center .review-detail-title').waitFor({ state: 'visible', timeout: 60000 });
}

const seeded = await seedReviewCenterUser();

const chromiumCandidates = [
    process.env.E2E_CHROMIUM_PATH,
    process.env.CHROMIUM_PATH,
    typeof chromium.executablePath === 'function' ? chromium.executablePath() : '',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
    '/usr/bin/google-chrome',
    '/usr/bin/google-chrome-stable',
    '/opt/google/chrome/chrome',
].filter(Boolean);
const chromiumExecutable = chromiumCandidates.find((candidate) => fs.existsSync(candidate));
const browser = await chromium.launch({
    headless: true,
    ...(chromiumExecutable ? { executablePath: chromiumExecutable } : {}),
    args: ['--no-sandbox', '--disable-gpu'],
});
const context = await browser.newContext({ viewport, deviceScaleFactor: 1, locale: 'zh-CN' });
const page = await context.newPage();

try {
    await login(page);
    await openReviewCenter(page);
    await page.waitForTimeout(500);

    const initial = await page.evaluate(() => {
        const workspace = document.querySelector('.reconciliation-workspace');
        const pageContainer = document.querySelector('.page-content-container');
        const review = document.querySelector('.review-center');
        const title = review.querySelector('.recon-title h1');
        const listBody = review.querySelector('.review-list-body');
        const detailBody = review.querySelector('.review-detail-body');
        const actions = review.querySelector('.review-actions');
        const firstRow = review.querySelector('.review-item');
        const filterChip = review.querySelector('.review-filters .v-chip');
        const searchFields = Array.from(review.querySelectorAll('.review-filter-controls .v-field'));
        const subtitle = review.querySelector('.recon-title .recon-muted');
        const tab = review.querySelector('.v-tabs .v-tab');
        const toolbarTitle = review.querySelector('.review-toolbar-title');
        const toolbarHint = review.querySelector('.review-toolbar-hint');
        const detailStatus = review.querySelector('.review-detail-status');
        const infoGrid = review.querySelector('.review-info-grid');
        const infoValue = review.querySelector('.review-info-item .review-info-value');
        const fileItem = Array.from(review.querySelectorAll('.review-info-item'))
            .find((item) => item.querySelector('.review-info-label')?.textContent?.trim() === '账单文件');
        const evidenceLink = review.querySelector('.review-evidence-link');
        const reasonChip = firstRow?.querySelector('.review-item-meta .v-chip');
        const actionButtons = Array.from(actions?.querySelectorAll('.v-btn') || []);
        const card = review.querySelector('.review-pending-card');
        const activeFilterChip = review.querySelector('.review-filter-chip--active');
        const inactiveFilterChip = review.querySelector('.review-filter-chip:not(.review-filter-chip--active)');
        const activeFilterCount = activeFilterChip?.querySelector('.review-filter-count');
        const inactiveFilterCount = inactiveFilterChip?.querySelector('.review-filter-count');
        const tabsWrap = Array.from(review.children).find((child) => child.classList?.contains('v-tabs')) || review.querySelector('.v-tabs');
        const selectedTab = review.querySelector('.v-tabs .v-tab--selected');
        const inactiveTab = review.querySelector('.v-tabs .v-tab:not(.v-tab--selected)');
        const searchFieldEl = review.querySelector('.review-filter-controls .v-field');
        const searchOutlineStart = review.querySelector('.review-filter-controls .v-field__outline__start');
        const placeholderInput = review.querySelector('.review-filter-controls input');
        const listHead = review.querySelector('.list-head');
        const layoutWrapper = document.querySelector('.layout-wrapper.layout-nav-type-vertical');
        const rowElements = Array.from(review.querySelectorAll('.review-item'));
        const reasonChips = rowElements.map((row) => row.querySelector('.review-item-meta .v-chip')).filter(Boolean);
        const warningReasonChip = reasonChips.find((chip) => chip.textContent?.includes('退款多候选'));
        const neutralReasonChip = reasonChips.find((chip) => chip.textContent?.includes('退款未找到原交易'));
        const rect = (el) => el ? el.getBoundingClientRect() : null;
        const styleOf = (el) => el ? getComputedStyle(el) : null;
        return {
            viewport: { width: innerWidth, height: innerHeight },
            docScrollHeight: document.documentElement.scrollHeight,
            bodyScrollHeight: document.body.scrollHeight,
            workspaceWidth: rect(workspace)?.width,
            pageContainerWidth: rect(pageContainer)?.width,
            workspaceMaxWidth: getComputedStyle(workspace).maxWidth,
            titleFontSize: parseFloat(getComputedStyle(title).fontSize),
            hasListBody: !!listBody,
            hasDetailBody: !!detailBody,
            hasListHead: !!review.querySelector('.list-head'),
            listScrollHeight: listBody?.scrollHeight || 0,
            listClientHeight: listBody?.clientHeight || 0,
            detailScrollHeight: detailBody?.scrollHeight || 0,
            detailClientHeight: detailBody?.clientHeight || 0,
            actionTop: rect(actions)?.top || 0,
            actionBottom: rect(actions)?.bottom || 0,
            actionsText: actions?.textContent || '',
            rowButtons: review.querySelectorAll('.review-item button').length,
            firstRowText: firstRow?.textContent?.replace(/\s+/g, ' ').trim() || '',
            firstRowSelected: firstRow?.classList.contains('selected') || false,
            detailTitle: review.querySelector('.review-detail-title')?.textContent?.trim() || '',
            searchControls: review.querySelectorAll('.review-filter-controls .v-field').length,
            rows: review.querySelectorAll('.review-item').length,
            filterChip: filterChip ? {
                height: rect(filterChip)?.height || 0,
                borderRadius: parseFloat(styleOf(filterChip).borderRadius) || 0,
                fontSize: parseFloat(styleOf(filterChip).fontSize) || 0,
            } : null,
            searchFields: searchFields.map((field) => ({
                width: rect(field)?.width || 0,
                height: rect(field)?.height || 0,
                borderRadius: parseFloat(styleOf(field).borderRadius) || 0,
                fontSize: parseFloat(styleOf(field).fontSize) || 0,
            })),
            subtitleFontSize: parseFloat(styleOf(subtitle)?.fontSize || '0'),
            tabFontSize: parseFloat(styleOf(tab)?.fontSize || '0'),
            toolbarTitleWeight: parseInt(styleOf(toolbarTitle)?.fontWeight || '0', 10),
            toolbarHint: toolbarHint ? {
                fontSize: parseFloat(styleOf(toolbarHint).fontSize) || 0,
                color: styleOf(toolbarHint).color,
            } : null,
            detailStatus: detailStatus ? {
                fontSize: parseFloat(styleOf(detailStatus).fontSize) || 0,
                backgroundColor: styleOf(detailStatus).backgroundColor,
                borderTopWidth: parseFloat(styleOf(detailStatus).borderTopWidth) || 0,
                beforeContent: getComputedStyle(detailStatus, '::before').content,
            } : null,
            infoLabels: Array.from(review.querySelectorAll('.review-info-item .review-info-label'))
                .map((label) => label.textContent?.trim() || ''),
            infoGrid: infoGrid ? {
                paddingTop: parseFloat(styleOf(infoGrid).paddingTop) || 0,
                paddingLeft: parseFloat(styleOf(infoGrid).paddingLeft) || 0,
                rowGap: parseFloat(styleOf(infoGrid).rowGap) || 0,
                columnGap: parseFloat(styleOf(infoGrid).columnGap) || 0,
            } : null,
            infoValue: infoValue ? {
                fontSize: parseFloat(styleOf(infoValue).fontSize) || 0,
                fontWeight: parseInt(styleOf(infoValue).fontWeight || '0', 10),
            } : null,
            evidenceHasIcon: !!evidenceLink?.querySelector('.v-icon'),
            evidenceFontSize: parseFloat(styleOf(evidenceLink)?.fontSize || '0'),
            fileValue: fileItem?.querySelector('.review-info-value')?.textContent?.trim() || '',
            firstRowHeight: rect(firstRow)?.height || 0,
            reasonChip: reasonChip ? {
                height: rect(reasonChip)?.height || 0,
                borderRadius: parseFloat(styleOf(reasonChip).borderRadius) || 0,
                fontSize: parseFloat(styleOf(reasonChip).fontSize) || 0,
            } : null,
            actionButtons: actionButtons.map((button) => ({
                text: button.textContent?.replace(/\s+/g, ' ').trim() || '',
                height: rect(button)?.height || 0,
                fontSize: parseFloat(styleOf(button).fontSize) || 0,
                fontWeight: parseInt(styleOf(button).fontWeight || '0', 10),
                color: styleOf(button).color,
                backgroundColor: styleOf(button).backgroundColor,
                borderTopColor: styleOf(button).borderTopColor,
                className: button.className?.toString?.() || '',
            })),
            scrollOverlayCount: review.querySelectorAll('.review-scrollbar-wrapper').length,
            listNativeScrollbarWidth: styleOf(listBody)?.scrollbarWidth || '',
            detailNativeScrollbarWidth: styleOf(detailBody)?.scrollbarWidth || '',
            card: card ? {
                backgroundColor: styleOf(card).backgroundColor,
                borderTopColor: styleOf(card).borderTopColor,
                boxShadow: styleOf(card).boxShadow,
                borderRadius: styleOf(card).borderRadius,
            } : null,
            filterChipColors: activeFilterChip && inactiveFilterChip ? {
                activeBackground: styleOf(activeFilterChip).backgroundColor,
                activeColor: styleOf(activeFilterChip).color,
                activeBorder: styleOf(activeFilterChip).borderTopColor,
                inactiveBackground: styleOf(inactiveFilterChip).backgroundColor,
                inactiveColor: styleOf(inactiveFilterChip).color,
                inactiveBorder: styleOf(inactiveFilterChip).borderTopColor,
            } : null,
            filterCountColors: activeFilterCount && inactiveFilterCount ? {
                active: styleOf(activeFilterCount).color,
                inactive: styleOf(inactiveFilterCount).color,
            } : null,
            tabsStyle: tabsWrap ? {
                borderBottomWidth: parseFloat(styleOf(tabsWrap).borderBottomWidth) || 0,
                borderBottomColor: styleOf(tabsWrap).borderBottomColor,
            } : null,
            selectedTab: selectedTab ? {
                color: styleOf(selectedTab).color,
                fontWeight: parseInt(styleOf(selectedTab).fontWeight || '0', 10),
            } : null,
            inactiveTabColor: styleOf(inactiveTab)?.color || '',
            searchFieldBackground: styleOf(searchFieldEl)?.backgroundColor || '',
            searchOutline: searchOutlineStart ? {
                borderColor: styleOf(searchOutlineStart).borderTopColor,
                opacity: parseFloat(styleOf(searchOutlineStart).opacity) || 0,
            } : null,
            placeholderColor: placeholderInput ? getComputedStyle(placeholderInput, '::placeholder').color : '',
            listHeadBorderBottomColor: styleOf(listHead)?.borderBottomColor || '',
            reasonWarn: warningReasonChip ? {
                backgroundColor: styleOf(warningReasonChip).backgroundColor,
                color: styleOf(warningReasonChip).color,
            } : null,
            reasonNeutral: neutralReasonChip ? {
                backgroundColor: styleOf(neutralReasonChip).backgroundColor,
                color: styleOf(neutralReasonChip).color,
            } : null,
            layoutBackground: styleOf(layoutWrapper)?.backgroundImage || '',
        };
    });

    assert.ok(
        initial.docScrollHeight <= initial.viewport.height,
        `review center must fit one screen: doc=${initial.docScrollHeight}, viewport=${initial.viewport.height}`,
    );
    assert.ok(initial.bodyScrollHeight <= initial.viewport.height, 'body must not scroll vertically');
    assert.ok(
        Math.abs(initial.workspaceWidth - initial.pageContainerWidth) <= 2,
        `review workspace should use the full page content width: ${initial.workspaceWidth} vs ${initial.pageContainerWidth}`,
    );
    assert.equal(initial.workspaceMaxWidth, 'none', 'review workspace must not keep the 1280px max-width');
    assert.ok(initial.titleFontSize >= 28, `review title should restore target size, got ${initial.titleFontSize}px`);
    assert.ok(initial.hasListBody, 'review list must have an independent scroll container (.review-list-body)');
    assert.ok(initial.hasDetailBody, 'review detail must have an independent scroll container (.review-detail-body)');
    assert.ok(initial.hasListHead, 'review list must restore the target column header');
    assert.ok(initial.listScrollHeight > initial.listClientHeight, 'left event list must overflow and be scrollable');
    assert.ok(initial.detailScrollHeight > initial.detailClientHeight, 'right detail body must overflow and be scrollable');
    assert.ok(initial.actionTop >= 0 && initial.actionBottom <= initial.viewport.height, 'action bar must be visible in the first screen');
    assert.match(initial.actionsText, /暂挂/);
    assert.match(initial.actionsText, /独立入账/);
    assert.match(initial.actionsText, /合并到所选原交易/);
    assert.equal(initial.rowButtons, 0, 'list rows must not show a per-row Details button');
    assert.equal(initial.firstRowSelected, true, 'first row must be selected by default');
    assert.ok(initial.detailTitle.length > 0 && initial.firstRowText.includes(initial.detailTitle), 'first row detail must load by default');
    assert.equal(initial.searchControls, 3, 'three search/source/account controls must be kept');
    assert.ok(initial.rows >= 30, 'seeded review list should be long enough to scroll');
    assert.ok(initial.filterChip, 'review filter chip must exist');
    assert.ok(initial.filterChip.borderRadius >= 20, 'top filter chips must be pill-shaped');
    assert.ok(initial.filterChip.height >= 26 && initial.filterChip.height <= 30, `top filter chip height should match target, got ${initial.filterChip.height}px`);
    assert.ok(initial.filterChip.fontSize <= 12.5, `top filter chip font size should match target, got ${initial.filterChip.fontSize}px`);
    assert.equal(initial.searchFields.length, 3, 'three search fields must exist');
    assert.ok(initial.searchFields.every((field) => Math.abs(field.height - 32) <= 1), 'search fields must be 32px high');
    assert.ok(initial.searchFields.every((field) => field.borderRadius <= 7), 'search fields must use the compact 6px radius');
    assert.ok(initial.searchFields.every((field) => field.fontSize <= 13), 'search fields must use the compact target font size');
    assert.ok(Math.abs(initial.searchFields[0].width - 210) <= 3, 'search input must be 210px wide');
    assert.ok(Math.abs(initial.searchFields[1].width - 145) <= 3, 'source filter must be 145px wide');
    assert.ok(Math.abs(initial.searchFields[2].width - 145) <= 3, 'account filter must be 145px wide');
    assert.ok(initial.subtitleFontSize >= 13.5, `subtitle should match target size, got ${initial.subtitleFontSize}px`);
    assert.ok(initial.tabFontSize >= 14.8, `tabs should match target size, got ${initial.tabFontSize}px`);
    assert.ok(initial.toolbarTitleWeight >= 800, `toolbar title should use target weight, got ${initial.toolbarTitleWeight}`);
    assert.ok(initial.toolbarHint, 'toolbar hint must exist');
    assert.equal(initial.toolbarHint.color, 'rgb(124, 115, 106)', 'toolbar hint should use the warm muted color');
    assert.ok(initial.detailStatus, 'detail status badge must use the target badge style');
    assert.ok(initial.detailStatus.fontSize <= 12.5, `detail status font size should match target, got ${initial.detailStatus.fontSize}px`);
    assert.notEqual(initial.detailStatus.backgroundColor, 'rgba(0, 0, 0, 0)', 'detail status badge needs a soft background');
    assert.ok(initial.detailStatus.borderTopWidth >= 1, 'detail status badge needs a border');
    assert.ok(initial.detailStatus.beforeContent && initial.detailStatus.beforeContent !== 'none', 'detail status badge needs a leading dot');
    assert.deepEqual(initial.infoLabels, ['日期', '来源', '账户', '状态', '账单文件'], 'detail info grid must drop description/reason rows');
    assert.ok(initial.infoGrid, 'detail info grid must exist');
    assert.ok(Math.abs(initial.infoGrid.paddingTop - 14) <= 1 && Math.abs(initial.infoGrid.paddingLeft - 16) <= 1, 'info grid padding should match target');
    assert.ok(initial.infoValue.fontSize >= 13.4 && initial.infoValue.fontWeight >= 500, 'info values should match target typography');
    assert.equal(initial.evidenceHasIcon, true, 'view bill details link must restore the file icon');
    assert.ok(initial.evidenceFontSize >= 12.4, 'evidence link font size should match target');
    assert.match(initial.fileValue, /批次 #\d+ · /, 'bill file value must include the batch prefix');
    assert.ok(initial.firstRowHeight <= 69, `list row height should match target density, got ${initial.firstRowHeight}px`);
    assert.ok(initial.reasonChip, 'list reason tag must exist');
    assert.ok(initial.reasonChip.height <= 21, `list reason tag should be compact, got ${initial.reasonChip.height}px`);
    assert.ok(initial.reasonChip.borderRadius <= 5, 'list reason tag should use the target 4px radius');
    assert.ok(initial.reasonChip.fontSize <= 11.5, 'list reason tag should use the target font size');
    assert.ok(initial.actionButtons.some((button) => button.height >= 37 && button.height <= 39), 'action buttons must be 38px high');
    const holdButton = initial.actionButtons.find((button) => button.text === '暂挂');
    const independentButton = initial.actionButtons.find((button) => button.text === '独立入账');
    const mergeButton = initial.actionButtons.find((button) => button.text === '合并到所选原交易');
    assert.ok(holdButton && holdButton.color === 'rgb(124, 115, 106)', 'hold must be a muted text button');
    assert.ok(independentButton && independentButton.color === 'rgb(78, 67, 58)', 'independent entry must be a neutral outlined button');
    assert.equal(independentButton.backgroundColor, 'rgb(255, 255, 255)', 'independent entry button must have a white background');
    assert.equal(independentButton.borderTopColor, 'rgba(54, 47, 42, 0.23)', 'independent entry button must use the warm border color');
    assert.ok(independentButton.fontWeight >= 700, 'independent entry button must use the target weight');
    assert.ok(mergeButton && mergeButton.className.includes('review-action-primary'), 'merge entry must use the primary action style');
    assert.equal(initial.scrollOverlayCount, 2, 'list and detail must use custom thin scrollbars');
    assert.equal(initial.listNativeScrollbarWidth, 'none', 'native list scrollbar must be hidden');
    assert.equal(initial.detailNativeScrollbarWidth, 'none', 'native detail scrollbar must be hidden');
    assert.ok(initial.card, 'review card surface must exist');
    assert.equal(initial.card.backgroundColor, 'rgb(255, 255, 255)', 'review card must have a white surface');
    assert.equal(initial.card.borderTopColor, 'rgba(54, 47, 42, 0.14)', 'review card must use the warm border color');
    assert.notEqual(initial.card.boxShadow, 'none', 'review card must use the target card shadow');
    assert.equal(initial.card.borderRadius, '14px', 'review card must use the target radius');
    assert.ok(initial.filterChipColors, 'filter chips must exist');
    assert.equal(initial.filterChipColors.activeBackground, 'rgb(248, 236, 223)', 'active filter chip must use the soft primary background');
    assert.equal(initial.filterChipColors.activeColor, 'rgb(169, 101, 47)', 'active filter chip must use the primary dark text color');
    assert.equal(initial.filterChipColors.activeBorder, 'rgb(231, 200, 168)', 'active filter chip must use the primary line color');
    assert.equal(initial.filterChipColors.inactiveBackground, 'rgb(255, 255, 255)', 'inactive filter chip must have a white background');
    assert.equal(initial.filterChipColors.inactiveColor, 'rgb(98, 88, 79)', 'inactive filter chip must use the target text color');
    assert.equal(initial.filterChipColors.inactiveBorder, 'rgba(54, 47, 42, 0.14)', 'inactive filter chip must use the warm border color');
    assert.ok(initial.filterCountColors, 'filter counts must be rendered separately');
    assert.equal(initial.filterCountColors.active, 'rgb(169, 101, 47)', 'active filter count must use the primary dark color');
    assert.equal(initial.filterCountColors.inactive, 'rgb(139, 129, 119)', 'inactive filter count must use the muted count color');
    assert.ok(initial.tabsStyle, 'review tabs must exist');
    assert.ok(initial.tabsStyle.borderBottomWidth >= 1, 'review tabs must restore the divider');
    assert.equal(initial.tabsStyle.borderBottomColor, 'rgba(54, 47, 42, 0.14)', 'review tabs divider must use the warm border color');
    assert.ok(initial.selectedTab, 'selected tab must exist');
    assert.equal(initial.selectedTab.color, 'rgb(169, 101, 47)', 'selected tab must use the primary dark color');
    assert.ok(initial.selectedTab.fontWeight >= 800, 'selected tab must use the target weight');
    assert.equal(initial.inactiveTabColor, 'rgb(95, 86, 77)', 'inactive tab must use the target text color');
    assert.equal(initial.searchFieldBackground, 'rgb(255, 255, 255)', 'search fields must have a white background');
    assert.ok(initial.searchOutline, 'search field outline must exist');
    assert.equal(initial.searchOutline.borderColor, 'rgba(54, 47, 42, 0.14)', 'search field outline must use the warm border color');
    assert.equal(initial.searchOutline.opacity, 1, 'search field outline must not inherit the default transparency');
    assert.equal(initial.placeholderColor, 'rgb(163, 154, 144)', 'search placeholder must use the target muted color');
    assert.equal(initial.listHeadBorderBottomColor, 'rgba(54, 47, 42, 0.14)', 'list head divider must use the warm border color');
    assert.ok(initial.reasonWarn, 'warning reason chip must exist');
    assert.equal(initial.reasonWarn.backgroundColor, 'rgb(255, 242, 220)', 'warning reason chip must use the warm warning background');
    assert.equal(initial.reasonWarn.color, 'rgb(169, 101, 0)', 'warning reason chip must use the warning text color');
    assert.ok(initial.reasonNeutral, 'neutral reason chip must exist');
    assert.equal(initial.reasonNeutral.backgroundColor, 'rgb(243, 239, 234)', 'neutral reason chip must use the neutral background');
    assert.equal(initial.reasonNeutral.color, 'rgb(124, 115, 106)', 'neutral reason chip must use the muted text color');
    assert.ok(initial.layoutBackground.includes('linear-gradient'), 'review page background must restore the target warm gradient');
    assert.ok(initial.layoutBackground.includes('radial-gradient'), 'review page background must keep the warm radial highlight');

    await page.evaluate(async () => { await document.fonts.ready; });
    await page.mouse.move(0, 0);
    await captureVisualBaseline(browser, page.locator('.review-center'), 'review-center');

    // 左侧列表可滚到最后一条；右侧详情滚动后操作栏仍固定可见。
    await page.locator('.review-center .review-list-body').evaluate((el) => { el.scrollTop = el.scrollHeight; });
    await page.locator('.review-center .review-detail-body').evaluate((el) => { el.scrollTop = el.scrollHeight; });
    await page.waitForTimeout(200);
    const scrolled = await page.evaluate(() => {
        const review = document.querySelector('.review-center');
        const listBody = review.querySelector('.review-list-body');
        const detailBody = review.querySelector('.review-detail-body');
        const actions = review.querySelector('.review-actions');
        const lastRow = listBody.lastElementChild;
        const listOverlay = review.querySelector('.review-scrollbar--list');
        const detailOverlay = review.querySelector('.review-scrollbar--detail');
        return {
            listScrollTop: listBody.scrollTop,
            listBodyBottom: listBody.getBoundingClientRect().bottom,
            lastRowBottom: lastRow.getBoundingClientRect().bottom,
            detailScrollTop: detailBody.scrollTop,
            actionBottom: actions.getBoundingClientRect().bottom,
            listOverlayVisible: listOverlay?.classList.contains('visible') || false,
            detailOverlayVisible: detailOverlay?.classList.contains('visible') || false,
            listThumbHeight: parseFloat(listOverlay?.querySelector('.review-scrollbar-thumb')?.style.height || '0'),
            detailThumbHeight: parseFloat(detailOverlay?.querySelector('.review-scrollbar-thumb')?.style.height || '0'),
        };
    });
    assert.ok(scrolled.listScrollTop > 0, 'left list should scroll independently');
    assert.ok(scrolled.lastRowBottom <= scrolled.listBodyBottom + 1, 'last event row should be reachable in list scroll area');
    assert.ok(scrolled.detailScrollTop > 0, 'right detail should scroll independently');
    assert.ok(scrolled.actionBottom <= initial.viewport.height, 'action bar must stay visible after detail scroll');
    assert.equal(scrolled.listOverlayVisible, true, 'thin list scrollbar must appear while scrolling');
    assert.equal(scrolled.detailOverlayVisible, true, 'thin detail scrollbar must appear while scrolling');
    assert.ok(scrolled.listThumbHeight > 0 && scrolled.detailThumbHeight > 0, 'thin scrollbar thumb must be measurable');
    await page.waitForTimeout(1100);
    const hiddenScrollbars = await page.evaluate(() => ({
        listVisible: document.querySelector('.review-scrollbar--list')?.classList.contains('visible') || false,
        detailVisible: document.querySelector('.review-scrollbar--detail')?.classList.contains('visible') || false,
    }));
    assert.equal(hiddenScrollbars.listVisible, false, 'thin list scrollbar must hide when idle');
    assert.equal(hiddenScrollbars.detailVisible, false, 'thin detail scrollbar must hide when idle');

    // 行内无“详情”按钮；点击第二行整行进入详情。
    const secondRow = page.locator('.review-center .review-item').nth(1);
    const secondRowTitle = (await secondRow.locator('.review-item-name').textContent())?.trim() || '';
    await secondRow.click();
    await page.waitForFunction(
        (expected) => document.querySelector('.review-center .review-detail-title')?.textContent?.trim() === expected,
        secondRowTitle,
        { timeout: 10000 },
    );
    assert.equal(await page.locator('.review-center .review-item.selected').count(), 1, 'only the clicked row should be selected');
    assert.ok((await page.locator('.review-center .review-item.selected').textContent())?.includes(secondRowTitle));

    // 搜索框保留且可筛选。
    const search = page.locator('.review-center .review-filter-controls input').first();
    await search.fill('微信红包退款1');
    await page.waitForTimeout(300);
    const filteredRows = await page.locator('.review-center .review-item').count();
    assert.ok(filteredRows > 0 && filteredRows < 40, `search should filter review items, got ${filteredRows}`);
    await search.fill('');
    await page.waitForTimeout(200);
    assert.equal(await page.locator('.review-center .review-item').count(), 40, 'clearing search should restore all rows');

    // 账单凭证弹窗：标题只保留“账单凭证”，按新信息架构分组展示。
    const currentDetailTitle = (await page.locator('.review-center .review-detail-title').textContent())?.trim() || '';
    await page.locator('.review-center .review-evidence-link').click();
    await page.locator('.review-evidence-dialog').waitFor({ state: 'visible', timeout: 10000 });
    await page.waitForTimeout(300);
    await page.evaluate(async () => { await document.fonts.ready; });
    await page.mouse.move(0, 0);
    await captureVisualBaseline(browser, page.locator('.review-evidence-dialog'), 'review-evidence-dialog');
    const evidenceDialog = await page.evaluate(() => {
        const root = document.querySelector('.review-evidence-dialog');
        const header = root?.querySelector('.review-evidence-head');
        const fieldLabels = Array.from(root?.querySelectorAll('.review-evidence-field-label') || [])
            .map((label) => label.textContent?.trim() || '');
        const fileRows = Array.from(root?.querySelectorAll('.review-evidence-file-row') || []);
        const footer = root?.querySelector('.review-evidence-footer');
        return {
            exists: !!root,
            width: root?.getBoundingClientRect().width || 0,
            borderRadius: root ? getComputedStyle(root).borderRadius : '',
            backgroundColor: root ? getComputedStyle(root).backgroundColor : '',
            title: root?.querySelector('.review-evidence-title')?.textContent?.trim() || '',
            headerText: header?.textContent?.replace(/\s+/g, ' ').trim() || '',
            hasSubtitle: !!header?.querySelector('.review-evidence-subtitle'),
            hasKicker: !!header?.querySelector('.review-evidence-kicker'),
            summaryText: root?.querySelector('.review-evidence-summary')?.textContent?.replace(/\s+/g, ' ').trim() || '',
            fieldLabels,
            reasonText: root?.querySelector('.review-evidence-reason-text')?.textContent?.trim() || '',
            fileNames: fileRows.map((row) => row.querySelector('.review-evidence-file-name')?.textContent?.trim() || ''),
            fileTypes: fileRows.map((row) => row.querySelector('.review-evidence-file-type')?.textContent?.trim() || ''),
            fileMeta: root?.querySelector('.review-evidence-file-meta')?.textContent?.replace(/\s+/g, ' ').trim() || '',
            readonlyText: root?.querySelector('.review-evidence-readonly')?.textContent?.replace(/\s+/g, ' ').trim() || '',
            closeButtonText: root?.querySelector('.review-evidence-close-btn')?.textContent?.trim() || '',
            hasFooter: !!footer,
        };
    });
    assert.equal(evidenceDialog.exists, true, 'bill evidence dialog must render with the dedicated dialog styles');
    assert.ok(Math.abs(evidenceDialog.width - 800) <= 2, `bill evidence dialog should be 800px wide, got ${evidenceDialog.width}`);
    assert.equal(evidenceDialog.borderRadius, '20px', 'bill evidence dialog should use the target radius');
    assert.equal(evidenceDialog.backgroundColor, 'rgb(255, 255, 255)', 'bill evidence dialog should have a white surface');
    assert.equal(evidenceDialog.title, '账单凭证', 'dialog title must be only 账单凭证');
    assert.equal(evidenceDialog.hasSubtitle, false, 'dialog must not show the removed subtitle');
    assert.equal(evidenceDialog.hasKicker, false, 'dialog must not show the removed kicker');
    assert.ok(!evidenceDialog.headerText.includes('查看账单原文'), 'dialog header must not repeat 查看账单原文');
    assert.ok(!evidenceDialog.headerText.includes('关联事件信息与导入账单文件'), 'dialog header must not show 关联...文件');
    assert.ok(evidenceDialog.summaryText.includes(currentDetailTitle), 'summary card should include the related event name');
    assert.ok(evidenceDialog.fieldLabels.includes('日期'));
    assert.ok(evidenceDialog.fieldLabels.includes('来源'));
    assert.ok(evidenceDialog.fieldLabels.includes('账户'));
    assert.ok(evidenceDialog.fieldLabels.length >= 3, 'event information fields must be grouped');
    assert.ok(evidenceDialog.reasonText.length > 0, 'review reason callout must be visible');
    assert.ok(evidenceDialog.fileNames.includes('layout-savings.csv'), 'bill file card must show the file name');
    assert.ok(evidenceDialog.fileTypes.includes('CSV'), 'bill file card must show the file type tag');
    assert.match(evidenceDialog.fileMeta, /批次 #1 · /, 'file card meta must include batch, event index and preview revision');
    assert.equal(evidenceDialog.readonlyText, '只读查看');
    assert.equal(evidenceDialog.closeButtonText, '关闭');
    assert.equal(evidenceDialog.hasFooter, true);
    await page.locator('.review-evidence-close-btn').click();
    await page.locator('.review-evidence-dialog').waitFor({ state: 'hidden', timeout: 10000 });

    // 待分类：全期间数据，且待核中心不再提供时间筛选。
    const savingsAccountId = await seedPostedUncategorizedTransactions(seeded.token);
    await openFreshWorkspace('#/reconciliation?screen=review');
    await page.locator('.review-center').waitFor({ state: 'visible', timeout: 60000 });
    await page.locator('.review-center .v-tab').nth(2).click();
    await page.waitForTimeout(700);
    const uncategorized = await page.evaluate(() => {
        const review = document.querySelector('.review-center');
        const card = Array.from(review?.querySelectorAll('.v-card') || [])
            .find((element) => element.querySelector('.v-card-title')?.textContent?.includes('已入账，待分类'));
        return {
            workspacePeriodBar: !!document.querySelector('.reconciliation-workspace .recon-period-bar'),
            monthInputs: review?.querySelectorAll('input[type="month"]').length || 0,
            hasViewingMonth: review?.textContent?.includes('查看月份') || false,
            tabText: review?.querySelectorAll('.v-tab')[2]?.textContent?.replace(/\s+/g, ' ').trim() || '',
            rowCount: card?.querySelectorAll('.recon-row').length || 0,
            rows: Array.from(card?.querySelectorAll('.recon-row') || [])
                .map((row) => row.textContent?.replace(/\s+/g, ' ').trim() || ''),
        };
    });
    assert.equal(uncategorized.workspacePeriodBar, false, 'review center must not show the workspace period bar');
    assert.equal(uncategorized.monthInputs, 0, 'review center must not render a month input');
    assert.equal(uncategorized.hasViewingMonth, false, 'review center must not show 查看月份');
    assert.match(uncategorized.tabText, /待分类\s+2/, 'uncategorized tab count must include all periods');
    assert.equal(uncategorized.rowCount, 2, 'uncategorized list must include rows from every period');
    assert.match(uncategorized.rows[0], /2027-01-15\s+便利店 购物/, 'newest uncategorized row must show full date');
    assert.match(uncategorized.rows[1], /2026-12-21\s+咖啡店 消费/, 'older uncategorized row must show full date');
    await page.evaluate(async () => { await document.fonts.ready; });
    await page.mouse.move(0, 0);
    await captureVisualBaseline(browser, page.locator('.review-center'), 'review-uncategorized');

    // 账户对账单：时间选择器移到标题行，交互与统计分析页一致。
    await openFreshWorkspace(`#/reconciliation?screen=statement&accountId=${savingsAccountId}`);
    await page.locator('.reconciliation-workspace .recon-title h1').waitFor({ state: 'visible', timeout: 60000 });
    await page.locator('.recon-period-selector').waitFor({ state: 'visible', timeout: 60000 });
    await page.waitForTimeout(500);
    const statementSelector = await readPeriodSelectorState();
    assert.equal(statementSelector.workspacePeriodBar, false, 'statement page must hide the old period bar');
    assert.equal(statementSelector.selectorInTitle, true, 'statement selector must be in the title row');
    assert.equal(statementSelector.groupButtonCount, 3, 'statement selector must keep previous/dropdown/next buttons');
    assert.equal(statementSelector.buttonLabels[1], '本月', 'statement selector should start on 本月');
    assert.ok(statementSelector.refreshExists, 'statement selector must include the refresh button');
    assert.match(statementSelector.period, /^\d{4}-\d{2}$/, 'statement page must expose the selected period');
    await page.evaluate(async () => { await document.fonts.ready; });
    await page.mouse.move(0, 0);
    await captureVisualBaseline(
        browser,
        page.locator('.reconciliation-workspace .recon-title'),
        'statement-period-title',
        'reconciliation-period-selector',
    );

    let periodMenu = await openPeriodMenu();
    let periodMenuItems = await periodMenu.locator('.v-list-item-title').allTextContents();
    assert.deepEqual(
        periodMenuItems.map((item) => item.trim()),
        ['本月', '上月', '自定义月份'],
        'statement period menu must expose monthly presets only',
    );
    const previousPeriod = shiftPeriod(statementSelector.period, -1);
    await periodMenu.locator('.v-list-item').filter({ hasText: '上月' }).click();
    await waitForDisplayedPeriod(previousPeriod);
    const previousState = await readPeriodSelectorState();
    assert.equal(previousState.period, previousPeriod, 'choosing 上月 must move the statement period back one month');
    assert.equal(previousState.buttonLabels[1], '上月', 'selector label must follow the 上月 preset');

    await page.locator('.recon-period-selector .v-btn-group button').nth(2).click();
    await waitForDisplayedPeriod(statementSelector.period);
    const restoredState = await readPeriodSelectorState();
    assert.equal(restoredState.period, statementSelector.period, 'next arrow must restore the current period');
    assert.equal(restoredState.buttonLabels[1], '本月', 'selector label must restore 本月');

    const customPeriod = shiftPeriod(statementSelector.period, -3);
    periodMenu = await openPeriodMenu();
    await periodMenu.locator('.v-list-item').filter({ hasText: '自定义月份' }).click();
    const customDialog = page.locator('.v-dialog:visible').last();
    await customDialog.locator('input[type="month"]').fill(customPeriod);
    await customDialog.getByRole('button', { name: '应用' }).click();
    await waitForDisplayedPeriod(customPeriod);
    const customState = await readPeriodSelectorState();
    assert.equal(customState.period, customPeriod, 'custom month must load the chosen period');
    assert.equal(customState.buttonLabels[1], customPeriod, 'custom month must display the chosen period');

    const refreshResponse = page.waitForResponse((response) => (
        response.url().includes('/reconciliation/statements.json') && response.request().method() === 'GET'
    ), { timeout: 15000 });
    await page.locator('.recon-period-selector button[aria-label="刷新"]').click();
    await refreshResponse;

    // 账单覆盖：使用同一套标题行时间选择器。
    await openFreshWorkspace('#/reconciliation?screen=coverage');
    await page.locator('.reconciliation-workspace .recon-title h1').waitFor({ state: 'visible', timeout: 60000 });
    await page.locator('.recon-period-selector').waitFor({ state: 'visible', timeout: 60000 });
    await page.waitForTimeout(500);
    const coverageSelector = await readPeriodSelectorState();
    assert.ok(coverageSelector.title.includes('账单覆盖'), `coverage title should stay 账单覆盖, got ${coverageSelector.title}`);
    assert.equal(coverageSelector.workspacePeriodBar, false, 'coverage page must hide the old period bar');
    assert.equal(coverageSelector.selectorInTitle, true, 'coverage selector must be in the title row');
    assert.equal(coverageSelector.groupButtonCount, 3, 'coverage selector must keep previous/dropdown/next buttons');
    assert.equal(coverageSelector.buttonLabels[1], '本月', 'coverage selector should start on 本月');
    assert.ok(coverageSelector.refreshExists, 'coverage selector must include the refresh button');
    await page.evaluate(async () => { await document.fonts.ready; });
    await page.mouse.move(0, 0);
    await captureVisualBaseline(
        browser,
        page.locator('.reconciliation-workspace .recon-title'),
        'coverage-period-title',
        'reconciliation-period-selector',
    );
    periodMenu = await openPeriodMenu();
    periodMenuItems = await periodMenu.locator('.v-list-item-title').allTextContents();
    assert.deepEqual(
        periodMenuItems.map((item) => item.trim()),
        ['本月', '上月', '自定义月份'],
        'coverage period menu must expose monthly presets only',
    );
    await page.keyboard.press('Escape');

    console.log('[e2e] review center layout checks passed', JSON.stringify({
        viewport,
        rows: initial.rows,
        listClientHeight: initial.listClientHeight,
        listScrollHeight: initial.listScrollHeight,
        detailClientHeight: initial.detailClientHeight,
        detailScrollHeight: initial.detailScrollHeight,
    }));
} finally {
    await browser.close();
}
