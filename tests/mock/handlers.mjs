// MSW 处理器：应用外壳只读接口 + 对账写入命令，全程合成数据。
// 状态存放在内存中，服务重启即复位；每个请求独立计数。
import { http, HttpResponse } from 'msw';
import { accounts, categoriesByType, tags, previewEvents, eventTransactions, fileMeta } from './scenario.mjs';

const ok = (result) => HttpResponse.json({ success: true, result });
const err = (status, errorCode, errorMessage, path) =>
    HttpResponse.json({ success: false, errorCode, errorMessage, path }, { status });

const demoUser = {
    username: 'demo', email: 'demo@example.com', nickname: '演示用户', avatar: '',
    defaultAccountId: '11', useLastReconciledTime: false, transactionEditScope: 0,
    language: 'zh-Hans', defaultCurrency: 'CNY', firstDayOfWeek: 0, fiscalYearStart: 1,
    calendarDisplayType: 0, dateDisplayType: 0, longDateFormat: 0, shortDateFormat: 0,
    longTimeFormat: 0, shortTimeFormat: 0, fiscalYearFormat: 0, currencyDisplayType: 0,
    numeralSystem: 0, decimalSeparator: 0, digitGroupingSymbol: 0, digitGrouping: 0,
    coordinateDisplayType: 0, expenseAmountColor: 0, incomeAmountColor: 0, emailVerified: true,
};

const state = {
    nextBatch: 0,
    nextCommand: 0,
    batches: new Map(),
    commands: new Map(),
    ledger: [], // 原生交易账本（提交后写入，供列表/详情回读）
    committedEvents: new Set(),
};

function groupCounts(events) {
    const counts = { total: events.length, new: 0, merge: 0, question: 0, ignore: 0 };
    for (const e of events) counts[e.group] += 1;
    return counts;
}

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
    http.get('/api/v1/data/statistics.json', () => ok({ totalAccountCount: '3', totalTransactionCategoryCount: '3', totalTransactionTagCount: '0', totalTransactionCount: String(state.ledger.length), totalTransactionPictureCount: '0', totalExplorationCount: '0', totalTransactionTemplateCount: '0', totalScheduledTransactionCount: '0', totalCustomIconCount: '0', totalImportPresetCount: '0' })),

    // ============ 应用外壳 · 账户 / 分类 / 标签 ============
    http.get('/api/v1/accounts/list.json', () => ok(accounts)),
    http.get('/api/v1/accounts/get.json', ({ request }) => {
        const id = new URL(request.url).searchParams.get('id');
        const a = accounts.find((x) => x.id === id);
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
        let items = state.ledger;
        if (minTime) items = items.filter((t) => t.time >= minTime);
        if (maxTime) items = items.filter((t) => t.time <= maxTime);
        return ok(pageByTime(items));
    }),
    http.get('/api/v1/transactions/list/by_month.json', ({ request }) => {
        const url = new URL(request.url);
        const year = Number(url.searchParams.get('year')) || 0;
        const month = Number(url.searchParams.get('month')) || 0;
        let items = state.ledger;
        if (year && month) items = items.filter((t) => { const m = monthOf(t.time); return m.year === year && m.month === month; });
        return ok({ items, totalCount: items.length });
    }),
    http.get('/api/v1/transactions/list/all.json', ({ request }) => {
        const url = new URL(request.url);
        const startTime = Number(url.searchParams.get('start_time')) || 0;
        const endTime = Number(url.searchParams.get('end_time')) || 0;
        let items = state.ledger;
        if (startTime) items = items.filter((t) => t.time >= startTime);
        if (endTime) items = items.filter((t) => t.time <= endTime);
        return ok(items);
    }),
    http.get('/api/v1/transactions/get.json', ({ request }) => {
        const id = new URL(request.url).searchParams.get('id');
        const tx = state.ledger.find((t) => t.id === id);
        return tx ? ok(tx) : err(400, 40000, '原生记录不存在', '/api/v1/transactions/get.json');
    }),

    // ============ 应用外壳 · 统计 / 对账 / 未对账计数 ============
    http.get('/api/v1/transactions/statistics.json', () => ok({ startTime: 1730000000, endTime: 1731000000, items: [] })),
    http.get('/api/v1/transactions/amounts.json', () => ok({})),
    http.get('/api/v1/transactions/amounts/daily.json', () => ok([])),
    http.get('/api/v1/transactions/statistics/trends.json', () => ok([])),
    http.get('/api/v1/transactions/statistics/asset_trends.json', () => ok([])),
    http.get('/api/v1/transactions/unreconciled_transaction_counts.json', () => ok({ items: [] })),
    http.get('/api/v1/transactions/reconciliation_statements.json', () =>
        ok({ transactions: [], totalInflows: '0.00', totalOutflows: '0.00', openingBalance: '0.00', closingBalance: '0.00' })),

    // ============ 对账 · 创建批次 / 上传 / 分析 / 预览 ============
    http.post('/api/v1/reconciliation/batches/create.json', () => {
        const batchId = `batch-${++state.nextBatch}`;
        state.batches.set(batchId, { files: [], rev: 0, events: null });
        return ok({ batchId });
    }),

    http.post('/api/v1/reconciliation/batches/upload.json', async ({ request }) => {
        const body = await request.json();
        const batch = state.batches.get(body.batchId);
        if (!batch) return err(404, 40400, '批次不可见', '/api/v1/reconciliation/batches/upload.json');
        const fileId = body.fileId || `file-${batch.files.length + 1}`;
        batch.files.push({ fileId, kind: body.kind, name: body.name || fileId, size: body.size || 0 });
        return ok({ batchId: body.batchId, fileId });
    }),

    http.post('/api/v1/reconciliation/batches/analyze.json', async ({ request }) => {
        const body = await request.json();
        const batch = state.batches.get(body.batchId);
        if (!batch) return err(404, 40400, '批次不可见', '/api/v1/reconciliation/batches/analyze.json');
        batch.rev += 1;
        batch.events = structuredClone(previewEvents);
        return ok({ batchId: body.batchId, jobId: `job-${body.batchId}`, batchRev: batch.rev });
    }),

    http.get('/api/v1/reconciliation/batches/preview.json', ({ request }) => {
        const url = new URL(request.url);
        const batch = state.batches.get(url.searchParams.get('batchId'));
        if (!batch || !batch.events) return err(404, 40400, '预览不可见', '/api/v1/reconciliation/batches/preview.json');
        const files = batch.files.map((f) => {
            const meta = fileMeta[f.kind] || fileMeta.savings;
            return { fileId: f.fileId, name: f.name, kind: f.kind, range: meta.range, count: meta.count, total: meta.total, status: 'ok' };
        });
        return ok({
            batchId: url.searchParams.get('batchId'),
            previewRev: batch.rev,
            sourceCount: batch.files.length,
            counts: groupCounts(batch.events),
            files,
            events: batch.events,
        });
    }),

    // ============ 对账 · 提交 / 进度 / 重试 ============
    http.post('/api/v1/reconciliation/batches/commit.json', async ({ request }) => {
        const body = await request.json();
        const prev = state.commands.get(body.requestId);
        if (prev) {
            if (prev.body === JSON.stringify(body)) return ok(prev.reply);
            return err(409, 40900, '请求号冲突', '/api/v1/reconciliation/batches/commit.json');
        }

        const items = [];
        for (const eventId of body.eventIds) {
            const ev = previewEvents.find((e) => e.eventId === eventId);
            if (!ev) {
                items.push({ eventId, state: 'stale', reused: false, transactionIds: [], reason: '事件已变化' });
                continue;
            }
            if (ev.group === 'question' || ev.group === 'ignore') {
                items.push({ eventId, state: 'failed', reused: false, transactionIds: [], reason: '需先裁决或忽略' });
                continue;
            }

            const txs = eventTransactions[eventId] || [];
            const transactionIds = txs.map((t) => t.id);
            const alreadyCommitted = state.committedEvents.has(eventId);
            if (!alreadyCommitted) {
                state.ledger.push(...txs);
                state.committedEvents.add(eventId);
            }
            items.push({ eventId, state: 'succeeded', reused: alreadyCommitted, transactionIds });
        }

        const succeeded = items.filter((i) => i.state === 'succeeded').length;
        const counts = { total: items.length, queued: 0, running: 0, waiting: 0, failed: 0, stale: 0, stopped: 0, succeeded };
        for (const i of items) counts[i.state] = (counts[i.state] || 0) + 1;
        const reply = {
            commandId: `cmd-${++state.nextCommand}`,
            requestId: body.requestId,
            batchId: body.batchId,
            state: succeeded === items.length ? 'completed' : 'partial',
            counts,
            items,
        };
        state.commands.set(body.requestId, { body: JSON.stringify(body), reply });
        return ok(reply);
    }),

    http.get('/api/v1/reconciliation/batches/progress.json', ({ request }) => {
        const url = new URL(request.url);
        const requestId = url.searchParams.get('requestId');
        const commandId = url.searchParams.get('commandId');
        if (!requestId && !commandId) return err(400, 40000, 'requestId 与 commandId 须传一个', '/api/v1/reconciliation/batches/progress.json');
        if (requestId && commandId) return err(400, 40000, 'requestId 与 commandId 只能传一个', '/api/v1/reconciliation/batches/progress.json');
        for (const [, v] of state.commands) {
            if ((requestId && v.reply.requestId === requestId) || (commandId && v.reply.commandId === commandId)) return ok(v.reply);
        }
        return err(404, 40400, '命令不存在', '/api/v1/reconciliation/batches/progress.json');
    }),

    http.post('/api/v1/reconciliation/batches/retry.json', async ({ request }) => {
        const body = await request.json();
        let old = null;
        for (const [, v] of state.commands) if (v.reply.commandId === body.commandId) old = v.reply;
        if (!old) return err(404, 40400, '命令不存在', '/api/v1/reconciliation/batches/retry.json');
        const commandId = `cmd-${++state.nextCommand}`;
        const items = old.items.map((i) => (i.state === 'failed' ? { ...i, state: 'succeeded', reused: false } : { ...i, reused: true }));
        return ok({
            commandId, requestId: body.requestId, batchId: old.batchId, state: 'completed',
            counts: { total: items.length, queued: 0, running: 0, waiting: 0, failed: 0, stale: 0, stopped: 0, succeeded: items.length },
            items,
        });
    }),
];

export { accounts, state };