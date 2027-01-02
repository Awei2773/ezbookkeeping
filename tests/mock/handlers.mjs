// MSW 处理器：应用外壳只读接口 + 对账写入命令，全程合成数据。
// 状态存放在内存中，服务重启即复位；每个请求独立计数。
import { http, HttpResponse } from 'msw';
import { accounts, categoriesByType, tags } from './scenario.mjs';
import {
    getWorkspaceSnapshot,
    getTransactionEvidence,
    createReconciliationBatch,
    uploadReconciliationFile,
    analyzeReconciliationBatch,
    getReconciliationPreview,
    commitReconciliationBatch,
    getReconciliationProgress,
    retryReconciliationBatch,
    resolveReconciliationEvent,
    retryReviewEvents,
    editTransactionCategory,
    setClosingAnchor,
    getOpeningPreview,
    confirmOpening,
    getUndoPreview,
    undoBatchAction,
    reopenBatchAction,
    storeValuations,
    saveInvestPlan,
    setInvestPlanNote,
    setInvestAllocations,
    bindBrokerAccount,
    removeMerchantRule,
    setModelSuggestion,
    getNativeTransactions,
    getNativeAccountBalances,
    getNativeReconciliationStatement,
    getNativeAmounts,
} from './workspace.mjs';

const ok = (result) => HttpResponse.json({ success: true, result });
const err = (status, errorCode, errorMessage, path) =>
    HttpResponse.json({ success: false, errorCode, errorMessage, path }, { status });

const result = (r, path) => r.error
    ? err(r.error.status, r.error.code, r.error.message, path)
    : ok(r.result);

function accountsWithBalances() {
    const balances = getNativeAccountBalances();
    return accounts.map((a) => ({
        ...a,
        balance: balances[a.id] != null ? (balances[a.id] / 100).toFixed(2) : a.balance,
    }));
}

const demoUser = {
    username: 'demo', email: 'demo@example.com', nickname: '演示用户', avatar: '',
    defaultAccountId: '11', useLastReconciledTime: false, transactionEditScope: 0,
    language: 'zh-Hans', defaultCurrency: 'CNY', firstDayOfWeek: 0, fiscalYearStart: 1,
    calendarDisplayType: 0, dateDisplayType: 0, longDateFormat: 0, shortDateFormat: 0,
    longTimeFormat: 0, shortTimeFormat: 0, fiscalYearFormat: 0, currencyDisplayType: 0,
    numeralSystem: 0, decimalSeparator: 0, digitGroupingSymbol: 0, digitGrouping: 0,
    coordinateDisplayType: 0, expenseAmountColor: 0, incomeAmountColor: 0, emailVerified: true,
};

function pageByTime(items) {
    return { items, nextTimeSequenceId: undefined, totalCount: items.length };
}

function monthOf(unixSec) {
    const d = new Date((unixSec + 8 * 3600) * 1000);
    return { year: d.getUTCFullYear(), month: d.getUTCMonth() + 1 };
}

export const handlers = [
    // ============ 应用外壳 · 登录 / 档案 ============
    http.post('/api/authorize.json', () => ok({ token: 'mock-token', need2FA: false, user: demoUser })),
    http.get('/api/v1/users/profile/get.json', () => ok({ ...demoUser, lastLoginAt: 1730000000 })),
    http.get('/api/v1/systems/version.json', () => ok({ version: '2.2.0', commitHash: 'mock', buildTime: '2026-12-23' })),
    http.get('/api/v1/exchange_rates/latest.json', () => ok({ dataSource: 'mock', referenceUrl: '', updateTime: 1730000000, baseCurrency: 'CNY', exchangeRates: [] })),
    http.get('/api/v1/transaction/templates/list.json', () => ok([])),
    http.get('/api/v1/import_presets/list.json', () => ok([])),
    http.get('/api/v1/insights/explorers/list.json', () => ok([])),
    http.get('/api/v1/custom_icons/list.json', () => ok([])),
    http.get('/api/v1/data/statistics.json', () => ok({ totalAccountCount: '5', totalTransactionCategoryCount: '7', totalTransactionTagCount: '0', totalTransactionCount: String(getNativeTransactions().length), totalTransactionPictureCount: '0', totalExplorationCount: '0', totalTransactionTemplateCount: '0', totalScheduledTransactionCount: '0', totalCustomIconCount: '0', totalImportPresetCount: '0' })),

    // ============ 应用外壳 · 账户 / 分类 / 标签 ============
    http.get('/api/v1/accounts/list.json', () => ok(accountsWithBalances())),
    http.get('/api/v1/accounts/get.json', ({ request }) => {
        const id = new URL(request.url).searchParams.get('id');
        const a = accountsWithBalances().find((x) => x.id === id);
        return a ? ok(a) : err(400, 40000, '账户不存在', '/api/v1/accounts/get.json');
    }),
    http.get('/api/v1/transaction/categories/list.json', () => ok(categoriesByType)),
    http.get('/api/v1/transaction/tags/list.json', () => ok(tags)),
    http.get('/api/v1/transaction/tags/groups/list.json', () => ok([])),

    // ============ 应用外壳 · 原生交易 ============
    http.get('/api/v1/transactions/list.json', ({ request }) => {
        const url = new URL(request.url);
        const minTime = Number(url.searchParams.get('min_time')) || 0;
        const maxTime = Number(url.searchParams.get('max_time')) || 0;
        let items = getNativeTransactions();
        if (minTime) items = items.filter((t) => t.time >= minTime);
        if (maxTime) items = items.filter((t) => t.time <= maxTime);
        return ok(pageByTime(items));
    }),
    http.get('/api/v1/transactions/list/by_month.json', ({ request }) => {
        const url = new URL(request.url);
        const year = Number(url.searchParams.get('year')) || 0;
        const month = Number(url.searchParams.get('month')) || 0;
        let items = getNativeTransactions();
        if (year && month) items = items.filter((t) => { const m = monthOf(t.time); return m.year === year && m.month === month; });
        return ok({ items, totalCount: items.length });
    }),
    http.get('/api/v1/transactions/list/all.json', ({ request }) => {
        const url = new URL(request.url);
        const startTime = Number(url.searchParams.get('start_time')) || 0;
        const endTime = Number(url.searchParams.get('end_time')) || 0;
        let items = getNativeTransactions();
        if (startTime) items = items.filter((t) => t.time >= startTime);
        if (endTime) items = items.filter((t) => t.time <= endTime);
        return ok(items);
    }),
    http.get('/api/v1/transactions/get.json', ({ request }) => {
        const id = new URL(request.url).searchParams.get('id');
        const tx = getNativeTransactions().find((t) => t.id === id);
        return tx ? ok(tx) : err(400, 40000, '原生记录不存在', '/api/v1/transactions/get.json');
    }),

    // ============ 应用外壳 · 统计 / 对账 / 未对账计数 ============
    http.get('/api/v1/transactions/statistics.json', () => ok({ startTime: 1730000000, endTime: 1731000000, items: [] })),
    http.get('/api/v1/transactions/amounts.json', ({ request }) => {
        const url = new URL(request.url);
        const query = url.searchParams.get('query') || '';
        const result = {};
        for (const part of query.split('|')) {
            const pieces = part.split('_');
            if (pieces.length < 3) {
                continue;
            }
            const [type, startText, endText] = pieces;
            const startTime = Number(startText);
            const endTime = Number(endText);
            if (!type || !Number.isFinite(startTime) || !Number.isFinite(endTime)) {
                continue;
            }
            result[type] = getNativeAmounts(startTime, endTime);
        }
        return ok(result);
    }),
    http.get('/api/v1/transactions/amounts/daily.json', () => ok([])),
    http.get('/api/v1/transactions/statistics/trends.json', () => ok([])),
    http.get('/api/v1/transactions/statistics/asset_trends.json', () => ok([])),
    http.get('/api/v1/transactions/unreconciled_transaction_counts.json', () => ok({ items: [] })),
    http.get('/api/v1/transactions/reconciliation_statements.json', ({ request }) => {
        const url = new URL(request.url);
        const accountId = url.searchParams.get('account_id') || '';
        const startTime = Number(url.searchParams.get('start_time')) || 0;
        const endTime = Number(url.searchParams.get('end_time')) || 0;
        if (!accountId) {
            return err(400, 40000, '缺少账户', '/api/v1/transactions/reconciliation_statements.json');
        }
        const statement = getNativeReconciliationStatement(accountId, startTime, endTime);
        return statement
            ? ok(statement)
            : err(400, 40000, '账户不存在', '/api/v1/transactions/reconciliation_statements.json');
    }),

    // ============ 对账 · 创建批次 / 上传 / 分析 / 预览 ============
    http.post('/api/v1/reconciliation/batches/create.json', () =>
        result(createReconciliationBatch(), '/api/v1/reconciliation/batches/create.json')),

    http.post('/api/v1/reconciliation/batches/upload.json', async ({ request }) => {
        const contentType = request.headers.get('content-type') || '';
        let body;
        if (contentType.includes('multipart/form-data')) {
            const form = await request.formData();
            const file = form.get('file');
            const hasFile = file && typeof file === 'object' && 'name' in file;
            body = {
                batchId: form.get('batchId'),
                fileId: form.get('fileId'),
                kind: form.get('kind') || undefined,
                name: hasFile ? file.name : form.get('name') || undefined,
                size: form.get('size') || (hasFile ? file.size : undefined),
            };
        } else {
            body = await request.json();
        }
        return result(uploadReconciliationFile(body), '/api/v1/reconciliation/batches/upload.json');
    }),

    http.post('/api/v1/reconciliation/batches/analyze.json', async ({ request }) => {
        const body = await request.json();
        return result(analyzeReconciliationBatch(body), '/api/v1/reconciliation/batches/analyze.json');
    }),

    http.get('/api/v1/reconciliation/batches/preview.json', ({ request }) => {
        const url = new URL(request.url);
        return result(getReconciliationPreview({
            batchId: url.searchParams.get('batchId'),
            previewRev: url.searchParams.get('previewRev'),
        }), '/api/v1/reconciliation/batches/preview.json');
    }),

    // ============ 对账 · 提交 / 进度 / 重试 ============
    http.post('/api/v1/reconciliation/batches/commit.json', async ({ request }) => {
        const body = await request.json();
        return result(commitReconciliationBatch(body), '/api/v1/reconciliation/batches/commit.json');
    }),

    http.get('/api/v1/reconciliation/batches/progress.json', ({ request }) => {
        const url = new URL(request.url);
        return result(getReconciliationProgress({
            requestId: url.searchParams.get('requestId'),
            commandId: url.searchParams.get('commandId'),
        }), '/api/v1/reconciliation/batches/progress.json');
    }),

    http.post('/api/v1/reconciliation/batches/retry.json', async ({ request }) => {
        const body = await request.json();
        return result(retryReconciliationBatch(body), '/api/v1/reconciliation/batches/retry.json');
    }),

    // ============ 对账工作台 · 只读模型（按页面拆分） ============
    http.get('/api/v1/reconciliation/meta.json', () => ok(getWorkspaceSnapshot().meta)),
    http.get('/api/v1/reconciliation/overview.json', () => {
        const snap = getWorkspaceSnapshot();
        return ok({ home: snap.view.home, pending: snap.view.pending });
    }),
    http.get('/api/v1/reconciliation/rows.json', () => ok({ rows: getWorkspaceSnapshot().view.rows })),
    http.get('/api/v1/reconciliation/transactions/evidence.json', ({ request }) => {
        const transactionId = new URL(request.url).searchParams.get('transaction_id') || '';
        return ok(getTransactionEvidence(transactionId));
    }),
    http.get('/api/v1/reconciliation/coverage.json', () => ok({ coverage: getWorkspaceSnapshot().view.coverage })),
    http.get('/api/v1/reconciliation/review.json', () => ok({ review: getWorkspaceSnapshot().view.review })),
    http.get('/api/v1/reconciliation/accounts.json', () => ok({ accounts: getWorkspaceSnapshot().view.accounts })),
    http.get('/api/v1/reconciliation/statements.json', () => ok({ statement: getWorkspaceSnapshot().view.statement })),
    http.get('/api/v1/reconciliation/stats.json', () => ok({ stats: getWorkspaceSnapshot().view.stats })),
    http.get('/api/v1/reconciliation/batches.json', () => ok({ batches: getWorkspaceSnapshot().view.batches })),
    http.get('/api/v1/reconciliation/invest.json', () => ok({ invest: getWorkspaceSnapshot().view.invest })),
    http.get('/api/v1/reconciliation/settings.json', () => ok({ settings: getWorkspaceSnapshot().view.settings })),

    // ============ 对账工作台 · 领域操作（正式接口） ============
    http.post('/api/v1/reconciliation/events/resolve.json', async ({ request }) => {
        const body = await request.json();
        return result(resolveReconciliationEvent(body), '/api/v1/reconciliation/events/resolve.json');
    }),
    http.post('/api/v1/reconciliation/review/retry.json', async ({ request }) => {
        await request.json().catch(() => ({}));
        return result(retryReviewEvents(), '/api/v1/reconciliation/review/retry.json');
    }),
    http.post('/api/v1/reconciliation/transactions/category.json', async ({ request }) => {
        const body = await request.json();
        return result(editTransactionCategory(body), '/api/v1/reconciliation/transactions/category.json');
    }),
    http.post('/api/v1/reconciliation/anchors.json', async ({ request }) => {
        const body = await request.json();
        return result(setClosingAnchor(body), '/api/v1/reconciliation/anchors.json');
    }),
    http.post('/api/v1/reconciliation/statements/opening-preview.json', async ({ request }) => {
        const body = await request.json();
        return result(getOpeningPreview(body), '/api/v1/reconciliation/statements/opening-preview.json');
    }),
    http.post('/api/v1/reconciliation/statements/opening-confirm.json', async ({ request }) => {
        const body = await request.json();
        return result(confirmOpening(body), '/api/v1/reconciliation/statements/opening-confirm.json');
    }),
    http.post('/api/v1/reconciliation/batches/undo-preview.json', async ({ request }) => {
        const body = await request.json();
        return result(getUndoPreview(body), '/api/v1/reconciliation/batches/undo-preview.json');
    }),
    http.post('/api/v1/reconciliation/batches/undo.json', async ({ request }) => {
        const body = await request.json();
        return result(undoBatchAction(body), '/api/v1/reconciliation/batches/undo.json');
    }),
    http.post('/api/v1/reconciliation/batches/reopen.json', async ({ request }) => {
        const body = await request.json();
        return result(reopenBatchAction(body), '/api/v1/reconciliation/batches/reopen.json');
    }),
    http.post('/api/v1/reconciliation/invest/valuations.json', async ({ request }) => {
        const body = await request.json();
        return result(storeValuations(body), '/api/v1/reconciliation/invest/valuations.json');
    }),
    http.post('/api/v1/reconciliation/invest/plans.json', async ({ request }) => {
        const body = await request.json();
        return result(saveInvestPlan(body), '/api/v1/reconciliation/invest/plans.json');
    }),
    http.post('/api/v1/reconciliation/invest/plans/note.json', async ({ request }) => {
        const body = await request.json();
        return result(setInvestPlanNote(body), '/api/v1/reconciliation/invest/plans/note.json');
    }),
    http.post('/api/v1/reconciliation/invest/allocations.json', async ({ request }) => {
        const body = await request.json();
        return result(setInvestAllocations(body), '/api/v1/reconciliation/invest/allocations.json');
    }),
    http.post('/api/v1/reconciliation/settings/binding.json', async ({ request }) => {
        await request.json().catch(() => ({}));
        return result(bindBrokerAccount(), '/api/v1/reconciliation/settings/binding.json');
    }),
    http.post('/api/v1/reconciliation/settings/rules/remove.json', async ({ request }) => {
        const body = await request.json();
        return result(removeMerchantRule(body), '/api/v1/reconciliation/settings/rules/remove.json');
    }),
    http.post('/api/v1/reconciliation/settings/suggestion.json', async ({ request }) => {
        const body = await request.json().catch(() => ({}));
        return result(setModelSuggestion(body), '/api/v1/reconciliation/settings/suggestion.json');
    }),
];
