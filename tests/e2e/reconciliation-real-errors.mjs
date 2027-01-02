// 真实后端错误路径与权限验收（不经过 mock）：
//   E2E_APP_URL=http://127.0.0.1:5174 node tests/e2e/reconciliation-real-errors.mjs
import assert from 'node:assert/strict';

const appUrl = (process.env.E2E_APP_URL || 'http://127.0.0.1:5174').replace(/\/$/, '');
const runId = Date.now();

function log(step) {
    console.log(`[e2e-errors] ${step}`);
}

function apiUrl(relativeUrl) {
    return relativeUrl.startsWith('/api/') ? `${appUrl}${relativeUrl}` : `${appUrl}/api/v1/${relativeUrl}`;
}

async function request(method, relativeUrl, { token, json, form } = {}) {
    const headers = { 'X-Timezone-Offset': '480', 'Accept-Language': 'zh-CN' };
    if (token) headers.Authorization = `Bearer ${token}`;
    if (json !== undefined) headers['Content-Type'] = 'application/json';
    const response = await fetch(apiUrl(relativeUrl), {
        method,
        headers,
        body: json !== undefined ? JSON.stringify(json) : form,
    });
    const text = await response.text();
    let body;
    try { body = JSON.parse(text); } catch { body = text; }
    return { status: response.status, body };
}

async function ok(method, relativeUrl, options) {
    const reply = await request(method, relativeUrl, options);
    if (reply.status !== 200 || !reply.body || reply.body.success !== true) {
        throw new Error(`${method} ${relativeUrl} -> ${reply.status} ${JSON.stringify(reply.body).slice(0, 400)}`);
    }
    return reply.body.result;
}

function categoryPayload() {
    const icon = '1';
    const color = '123456';
    return [
        {
            name: '日常', type: 2, icon, iconType: 0, color, comment: '',
            subCategories: ['购物', '餐饮', '待分类'].map((name) => ({ name, type: 2, icon, iconType: 0, color, comment: '' })),
        },
        {
            name: '收入', type: 1, icon, iconType: 0, color, comment: '',
            subCategories: ['退款', '其他收入'].map((name) => ({ name, type: 1, icon, iconType: 0, color, comment: '' })),
        },
    ];
}

async function registerUser(suffix) {
    const username = `reconerr${runId}${suffix}`;
    const password = 'password123';
    const register = await ok('POST', '/api/register.json', {
        json: {
            username, email: `${username}@example.com`, nickname: '错误路径验收', password,
            language: 'zh-CN', defaultCurrency: 'CNY', firstDayOfWeek: 0,
            expenseAmountColor: 0, incomeAmountColor: 0,
            categories: categoryPayload(),
        },
    });
    assert.ok(register.token, 'register should return token');
    const account = await ok('POST', 'accounts/add.json', {
        token: register.token,
        json: {
            name: '招行储蓄卡', category: 2, type: 1, icon: '1', iconType: 0,
            color: '123456', currency: 'CNY', balance: '0', balanceTime: 0,
            comment: '', creditCardStatementDate: 0, creditCardLimit: '',
        },
    });
    const accounts = await ok('GET', 'accounts/list.json', { token: register.token });
    const savings = accounts.find((item) => item.name === '招行储蓄卡');
    assert.ok(savings, 'account should be created');
    return { token: register.token, accountId: savings.id, username, password };
}

async function createBatch(token) {
    return (await ok('POST', 'reconciliation/batches/create.json', { token, json: {} })).batchId;
}

async function upload(token, batchId, fileId, kind, name, content) {
    const form = new FormData();
    form.append('batchId', batchId);
    form.append('fileId', fileId);
    form.append('kind', kind);
    form.append('name', name);
    form.append('size', String(content.length));
    form.append('file', new File([content], name, { type: 'application/octet-stream' }));
    return ok('POST', 'reconciliation/batches/upload.json', { token, form });
}

async function analyze(token, batchId, fileIds, accountIds) {
    return ok('POST', 'reconciliation/batches/analyze.json', { token, json: { batchId, fileIds, accountIds } });
}

async function preview(token, batchId, rev) {
    return ok('GET', `reconciliation/batches/preview.json?batchId=${batchId}&previewRev=${rev}`, { token });
}

async function rowsCount(token) {
    return (await ok('GET', 'reconciliation/rows.json?period=2026-12', { token })).rows.length;
}

function csv(day, description, amount) {
    return Buffer.from(`date,description,amount\n2026-12-${day},${description},${amount}\n`, 'utf8');
}

const goodFileRange = (fileId) => ({ fileId, start: '2026-12-01', end: '2026-12-31' });

async function main() {
    log('register user A and user B');
    const userA = await registerUser('a');
    const userB = await registerUser('b');

    log('failed file is isolated and valid file still commits');
    let batch = await createBatch(userA.token);
    await upload(userA.token, batch, 'bad-pdf', 'savings', 'broken.pdf', Buffer.from('%PDF-1.4\nnot a pdf', 'utf8'));
    await upload(userA.token, batch, 'good-1', 'savings', 'good.csv', csv('10', '隔离测试', '-12.00'));
    let rev = (await analyze(userA.token, batch, ['bad-pdf', 'good-1'], [userA.accountId])).batchRev;
    let result = await preview(userA.token, batch, rev);
    const badFile = result.files.find((item) => item.fileId === 'bad-pdf');
    const goodFile = result.files.find((item) => item.fileId === 'good-1');
    assert.equal(badFile.status, 'error');
    assert.ok(badFile.error && badFile.error.length > 0);
    assert.equal(goodFile.status, 'ok');
    assert.equal(result.counts.total, 1);
    let event = result.events.find((item) => item.selectable);
    assert.ok(event);
    let commit = await ok('POST', 'reconciliation/batches/commit.json', {
        token: userA.token,
        json: { requestId: `c-iso-${runId}`, batchId: batch, previewRev: rev, eventIds: [event.eventId], fileRanges: [goodFileRange('good-1')] },
    });
    assert.equal(commit.state, 'completed');
    assert.equal(await rowsCount(userA.token), 1);

    log('invalid flow range returns 400 and missing file returns 404');
    batch = await createBatch(userA.token);
    await upload(userA.token, batch, 'file-range', 'savings', 'range.csv', csv('11', '非法范围', '-5.00'));
    rev = (await analyze(userA.token, batch, ['file-range'], [userA.accountId])).batchRev;
    result = await preview(userA.token, batch, rev);
    event = result.events.find((item) => item.selectable);
    let reply = await request('POST', 'reconciliation/batches/commit.json', {
        token: userA.token,
        json: {
            requestId: `c-bad-range-${runId}`, batchId: batch, previewRev: rev, eventIds: [event.eventId],
            fileRanges: [{ fileId: 'file-range', start: '2026-12-31', end: '2026-12-01' }],
        },
    });
    assert.equal(reply.status, 400);
    assert.equal(reply.body.success, false);
    assert.equal(await rowsCount(userA.token), 1);
    reply = await request('POST', 'reconciliation/batches/commit.json', {
        token: userA.token,
        json: {
            requestId: `c-missing-file-${runId}`, batchId: batch, previewRev: rev, eventIds: [event.eventId],
            fileRanges: [{ fileId: 'missing-file', start: '2026-12-01', end: '2026-12-31' }],
        },
    });
    assert.equal(reply.status, 404);
    assert.equal(await rowsCount(userA.token), 1);

    log('stale preview revision returns 409');
    await upload(userA.token, batch, 'file-range-2', 'savings', 'range2.csv', csv('12', '新文件', '-6.00'));
    reply = await request('POST', 'reconciliation/batches/commit.json', {
        token: userA.token,
        json: { requestId: `c-stale-${runId}`, batchId: batch, previewRev: rev, eventIds: [event.eventId], fileRanges: [goodFileRange('file-range')] },
    });
    assert.equal(reply.status, 409);
    reply = await request('GET', `reconciliation/batches/preview.json?batchId=${batch}&previewRev=${rev}`, { token: userA.token });
    assert.equal(reply.status, 409);
    rev = (await analyze(userA.token, batch, ['file-range', 'file-range-2'], [userA.accountId])).batchRev;
    result = await preview(userA.token, batch, rev);
    assert.equal(result.counts.new, 2);
    commit = await ok('POST', 'reconciliation/batches/commit.json', {
        token: userA.token,
        json: {
            requestId: `c-after-stale-${runId}`, batchId: batch, previewRev: rev,
            eventIds: result.events.filter((item) => item.selectable).map((item) => item.eventId),
            fileRanges: [goodFileRange('file-range'), goodFileRange('file-range-2')],
        },
    });
    assert.equal(commit.state, 'completed');
    assert.equal(await rowsCount(userA.token), 3);

    log('duplicate content is deduplicated within and across batches');
    const duplicateContent = csv('13', '重复文件', '-7.00');
    batch = await createBatch(userA.token);
    await upload(userA.token, batch, 'dup-a', 'savings', 'dup-a.csv', duplicateContent);
    await upload(userA.token, batch, 'dup-b', 'savings', 'dup-b.csv', duplicateContent);
    rev = (await analyze(userA.token, batch, ['dup-a', 'dup-b'], [userA.accountId])).batchRev;
    result = await preview(userA.token, batch, rev);
    const dupA = result.files.find((item) => item.fileId === 'dup-a');
    const dupB = result.files.find((item) => item.fileId === 'dup-b');
    assert.equal(Boolean(dupA.duplicate), !Boolean(dupB.duplicate));
    assert.equal([dupA, dupB].filter((item) => !item.duplicate).length, 1);
    assert.equal(result.counts.total, 1);
    event = result.events.find((item) => item.selectable);
    const dupCommitRequest = {
        requestId: `c-dup-${runId}`, batchId: batch, previewRev: rev, eventIds: [event.eventId],
        fileRanges: [goodFileRange('dup-a'), goodFileRange('dup-b')],
    };
    commit = await ok('POST', 'reconciliation/batches/commit.json', { token: userA.token, json: dupCommitRequest });
    assert.equal(commit.state, 'completed');
    assert.equal(await rowsCount(userA.token), 4);
    const nextBatch = await createBatch(userA.token);
    await upload(userA.token, nextBatch, 'dup-c', 'savings', 'dup-c.csv', duplicateContent);
    rev = (await analyze(userA.token, nextBatch, ['dup-c'], [userA.accountId])).batchRev;
    result = await preview(userA.token, nextBatch, rev);
    assert.equal(result.files[0].duplicate, true);
    assert.equal(result.counts.total, 0);

    log('requestId replay is idempotent and different payload conflicts');
    const replay = await ok('POST', 'reconciliation/batches/commit.json', { token: userA.token, json: dupCommitRequest });
    assert.equal(replay.commandId, commit.commandId);
    assert.equal(await rowsCount(userA.token), 4);
    reply = await request('POST', 'reconciliation/batches/commit.json', {
        token: userA.token,
        json: { ...dupCommitRequest, eventIds: ['unknown-event'] },
    });
    assert.equal(reply.status, 409);

    log('cross-user access is rejected without leaking objects');
    batch = await createBatch(userA.token);
    await upload(userA.token, batch, 'private-file', 'savings', 'private.csv', csv('14', '跨用户', '-8.00'));
    rev = (await analyze(userA.token, batch, ['private-file'], [userA.accountId])).batchRev;
    result = await preview(userA.token, batch, rev);
    event = result.events.find((item) => item.selectable);
    for (const attempt of [
        () => request('GET', `reconciliation/batches/preview.json?batchId=${batch}&previewRev=${rev}`, { token: userB.token }),
        () => request('POST', 'reconciliation/batches/analyze.json', { token: userB.token, json: { batchId: batch, fileIds: ['private-file'], accountIds: [userB.accountId] } }),
        () => request('POST', 'reconciliation/batches/upload.json', {
            token: userB.token,
            form: (() => {
                const form = new FormData();
                form.append('batchId', batch);
                form.append('fileId', 'intrusion');
                form.append('kind', 'savings');
                form.append('file', new File([csv('15', '入侵', '-1.00')], 'intrusion.csv'));
                return form;
            })(),
        }),
        () => request('POST', 'reconciliation/batches/commit.json', {
            token: userB.token,
            json: { requestId: `c-cross-${runId}`, batchId: batch, previewRev: rev, eventIds: [event.eventId] },
        }),
        () => request('GET', `reconciliation/batches/progress.json?requestId=${dupCommitRequest.requestId}`, { token: userB.token }),
    ]) {
        const crossReply = await attempt();
        assert.equal(crossReply.status, 404);
        assert.equal(crossReply.body.success, false);
    }
    assert.equal(await rowsCount(userB.token), 0);

    log('failed file can be replaced by the same fileId and re-analysed');
    batch = await createBatch(userA.token);
    await upload(userA.token, batch, 'reupload', 'savings', 'broken.pdf', Buffer.from('%PDF-1.4\nnot a pdf', 'utf8'));
    rev = (await analyze(userA.token, batch, ['reupload'], [userA.accountId])).batchRev;
    result = await preview(userA.token, batch, rev);
    assert.equal(result.files[0].status, 'error');
    await upload(userA.token, batch, 'reupload', 'savings', 'fixed.csv', csv('16', '重传修复', '-9.00'));
    rev = (await analyze(userA.token, batch, ['reupload'], [userA.accountId])).batchRev;
    result = await preview(userA.token, batch, rev);
    assert.equal(result.files[0].status, 'ok');
    assert.equal(result.counts.new, 1);
    event = result.events.find((item) => item.selectable);
    commit = await ok('POST', 'reconciliation/batches/commit.json', {
        token: userA.token,
        json: { requestId: `c-reupload-${runId}`, batchId: batch, previewRev: rev, eventIds: [event.eventId] },
    });
    assert.equal(commit.state, 'completed');
    assert.equal(await rowsCount(userA.token), 5);

    log('undo, reopen and resume work through the real API');
    const batchesBeforeUndo = await ok('GET', 'reconciliation/batches.json', { token: userA.token });
    const firstBatch = batchesBeforeUndo.batches.find((item) => item.seq === 1);
    assert.ok(firstBatch, 'first batch should exist with done events');
    assert.equal(firstBatch.counts.done, 1);
    const undoPreview = await ok('POST', 'reconciliation/batches/undo-preview.json', { token: userA.token, json: { batchSeq: 1 } });
    assert.equal(undoPreview.events.length, 1);
    const undoEventId = undoPreview.removable[0];
    assert.ok(undoEventId);
    let undoReply = await ok('POST', 'reconciliation/batches/undo.json', {
        token: userA.token,
        json: { requestId: `undo-api-${runId}`, batchSeq: 1, eventIds: [undoEventId] },
    });
    assert.equal(undoReply, true);
    assert.equal(await rowsCount(userA.token), 4);
    const sameUndo = await ok('POST', 'reconciliation/batches/undo.json', {
        token: userA.token,
        json: { requestId: `undo-api-${runId}`, batchSeq: 1, eventIds: [undoEventId] },
    });
    assert.equal(sameUndo, true);
    reply = await request('POST', 'reconciliation/batches/undo.json', {
        token: userA.token,
        json: { requestId: `undo-api-${runId}`, batchSeq: 1, eventIds: ['another-event'] },
    });
    assert.equal(reply.status, 409);
    let batches = await ok('GET', 'reconciliation/batches.json', { token: userA.token });
    let firstView = batches.batches.find((item) => item.seq === 1);
    assert.equal(firstView.counts.removed, 1);
    assert.equal(firstView.counts.done, 0);

    const reopenReply = await ok('POST', 'reconciliation/batches/reopen.json', {
        token: userA.token,
        json: { requestId: `reopen-api-${runId}`, batchSeq: 1 },
    });
    assert.equal(reopenReply, true);
    assert.equal(await rowsCount(userA.token), 4);
    batches = await ok('GET', 'reconciliation/batches.json', { token: userA.token });
    firstView = batches.batches.find((item) => item.seq === 1);
    assert.equal(firstView.counts.removed, 0);
    assert.equal(firstView.counts.wait, 1);
    let review = await ok('GET', 'reconciliation/review.json', { token: userA.token });
    assert.ok(review.review.todo.some((item) => item.eventId === undoEventId));

    const resumeReply = await ok('POST', 'reconciliation/events/resolve.json', {
        token: userA.token,
        json: { eventId: undoEventId, action: 'resume' },
    });
    assert.equal(resumeReply, true);
    assert.equal(await rowsCount(userA.token), 5);
    batches = await ok('GET', 'reconciliation/batches.json', { token: userA.token });
    firstView = batches.batches.find((item) => item.seq === 1);
    assert.equal(firstView.counts.wait, 0);
    assert.equal(firstView.counts.done, 1);
    review = await ok('GET', 'reconciliation/review.json', { token: userA.token });
    assert.ok(!review.review.todo.some((item) => item.eventId === undoEventId));

    log('empty upload is rejected');
    reply = await request('POST', 'reconciliation/batches/upload.json', {
        token: userA.token,
        form: (() => {
            const form = new FormData();
            form.append('batchId', batch);
            form.append('fileId', 'empty');
            form.append('kind', 'savings');
            form.append('file', new File([new Uint8Array(0)], 'empty.csv'));
            return form;
        })(),
    });
    assert.equal(reply.status, 400);
    assert.equal(reply.body.success, false);

    log('E2E ERRORS PASSED');
}

main().catch((error) => {
    console.error(error);
    process.exit(1);
});
