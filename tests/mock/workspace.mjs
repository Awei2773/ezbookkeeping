// 多源对账工作台：演示用合成账本（内存态，重启复位）。
// 逻辑对齐 docs/specs/reconciliation/prototype.html 的确认原型；
// 金额单位：分；账号索引（0..4）对应 workspace 的五个示例账户。
// 真实四源解析、持久化与并发控制属后续阶段，此处只服务前端演示。

import fs from 'node:fs';

function currentPeriod() {
    const now = new Date(Date.now() + 8 * 3600 * 1000);
    return `${now.getUTCFullYear()}-${String(now.getUTCMonth() + 1).padStart(2, '0')}`;
}

const DEFAULT_PERIOD = currentPeriod();
const DEMO_DATA = JSON.parse(fs.readFileSync(new URL('./reconciliation-demo.json', import.meta.url), 'utf8'));
const DEMO_FILES = [...DEMO_DATA.files].sort((a, b) => a.slot - b.slot);

export const accounts = [
    { index: 0, id: '11', name: '招行储蓄卡', short: '储', kind: 'bank', isLiability: false },
    { index: 1, id: '12', name: '微信零钱', short: '微', kind: 'wallet', isLiability: false },
    { index: 2, id: '14', name: '支付宝余额', short: '支', kind: 'wallet', isLiability: false },
    { index: 3, id: '13', name: '天天基金', short: '基', kind: 'investment', isLiability: false },
    { index: 4, id: '15', name: '招行信用卡', short: '信', kind: 'credit', isLiability: true },
];

export const files = [];

for (const item of DEMO_FILES) {
    files[item.slot] = {
        index: item.slot,
        name: item.name,
        extension: item.extension,
        startDay: Number(item.coverageStartDay ?? item.rangeStart.slice(8, 10)),
        endDay: Number(item.coverageEndDay ?? item.rangeEnd.slice(8, 10)),
        accountIndex: accounts.findIndex((account) => account.id === item.accountId),
        rangeStart: item.rangeStart,
        rangeEnd: item.rangeEnd,
    };
}

// 示例文件角色（仅供内部合成使用，不再作为可勾选的示例文件暴露给界面）。
// 任意上传文件在 mock 中按来源类型依次占用这些角色，从而产出与示例相同的预览。
const KIND_ROLES = DEMO_DATA.kindRoles;
const DEMO_EVENTS = [...DEMO_DATA.events].sort((a, b) => a.index - b.index);
const SLOT_META = Object.fromEntries(DEMO_FILES.map((file) => [
    file.slot,
    {
        template: file.template,
        pages: file.pages,
        count: file.count,
        total: file.total,
    },
]));

const EVENT_SOURCES = DEMO_EVENTS.map((event) => event.source);
const EVENT_DAYS = DEMO_EVENTS.map((event) => Number(event.date.slice(8, 10)));
const EVENT_ACCOUNT_IDS = DEMO_EVENTS.map((event) => event.accountId);
const EVENT_CATEGORY_IDS = DEMO_EVENTS.map((event) => event.categoryId);
const EVENT_CATEGORY_NAMES = DEMO_EVENTS.map((event) => event.category || '');
const EVENT_AMOUNTS = DEMO_EVENTS.map((event) => event.amount);

const KIND_LABELS = { savings: '招行储蓄卡', card: '招行信用卡', wechat: '微信支付', alipay: '支付宝' };
const VALID_KINDS = ['savings', 'card', 'wechat', 'alipay'];

function splitPeriod(period) {
    const m = /^(\d{4})-(\d{2})$/.exec(period || '');
    if (!m) {
        return null;
    }
    const year = Number(m[1]);
    const month = Number(m[2]);
    if (month < 1 || month > 12) {
        return null;
    }
    return { year, month };
}

function lastDayOfMonth(period) {
    const p = splitPeriod(period);
    return new Date(Date.UTC(p.year, p.month, 0)).getUTCDate();
}

function shiftPeriod(period, deltaMonths) {
    const p = splitPeriod(period);
    const total = p.year * 12 + (p.month - 1) + deltaMonths;
    const ny = Math.floor(total / 12);
    const nm = (total % 12) + 1;
    return `${ny}-${String(nm).padStart(2, '0')}`;
}

function periodDate(period, dayOfMonth, hour = 4) {
    const p = splitPeriod(period);
    // 04:00 UTC = 12:00 Asia/Shanghai，对齐原型里“仅日期按中午占位”的约定。
    return Math.floor(Date.UTC(p.year, p.month - 1, dayOfMonth, hour) / 1000);
}

function inferKind(name, kind) {
    if (VALID_KINDS.includes(kind)) {
        return kind;
    }
    const n = String(name || '').toLowerCase();
    if (n.includes('信用卡') || n.includes('credit') || n.includes('card')) {
        return 'card';
    }
    if (n.includes('微信') || n.includes('wechat')) {
        return 'wechat';
    }
    if (n.includes('支付宝') || n.includes('alipay')) {
        return 'alipay';
    }
    if (n.includes('储蓄卡') || n.includes('储蓄') || n.includes('bank') || n.includes('debit')) {
        return 'savings';
    }
    if (n.endsWith('.xlsx') || n.endsWith('.xls')) {
        return 'wechat';
    }
    if (n.endsWith('.csv')) {
        return 'alipay';
    }
    return 'savings';
}

function isBrokenFileName(name) {
    return typeof name === 'string' && (name.includes('缺页') || name.includes('不完整'));
}

function isValidDateValue(value) {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(String(value || ''))) {
        return false;
    }
    const [year, month, dayOfMonth] = String(value).split('-').map(Number);
    const date = new Date(Date.UTC(year, month - 1, dayOfMonth));
    return date.getUTCFullYear() === year
        && date.getUTCMonth() === month - 1
        && date.getUTCDate() === dayOfMonth;
}

const eventNames = DEMO_EVENTS.map((event) => event.name);
const eventIdsBy = [['c', 'w'], ['f'], [], ['l'], ['k'], ['r'], ['u'], [], []];
const eventDescriptions = DEMO_EVENTS.map((event) => event.description);

const PRODUCTS = ['天天基金', '朝朝宝', '朝朝盈 2 号', '余额宝', '支付宝基金', '中信建投'];

const dep = (i) => (i === 5 ? 0 : i === 6 ? 4 : -1);

const day = (n) => String(n).padStart(2, '0');

function initState() {
    return {
        period: DEFAULT_PERIOD,
        seq: 0,
        nextBatch: 0,
        nextCommand: 0,
        nextPreview: 0,
        base: [null, 9000, 10000, 4000, null],
        anchor: [null, 6500, null, null, null],
        decision: '',
        edits: {},
        plan: '',
        rules: {},
        hist: [],
        removed: [],
        values: [null, null, null, null, null, null],
        versions: [],
        alloc: [0, 0, 0, 0, 0, 0],
        plans: [{ amount: 3000, frequency: '每日', effectiveDate: `${String(splitPeriod(DEFAULT_PERIOD).month).padStart(2, '0')}/01` }],
        others: [],
        bind: false,
        off: false,
        hide: false,
        batches: [],
        fileNames: {},
        openBatch: null,
        commands: {},
    };
}

let state = initState();

const activeEvents = (s) => s.batches.flatMap((b) => b.done);
const appliedFiles = (s) => s.batches.filter((b) => !b.undo).flatMap((b) => b.ids);
const hasFile = (s, i) => appliedFiles(s).includes(i);
const isPending = (s) => hasFile(s, 3) && !s.decision;
const backlog = (s) => s.batches.flatMap((b) => b.wait.concat(b.fail));
const currentFileNames = (s, ids) => ids.map((i) => s.fileNames[i] || (files[i] ? files[i].name : `文件 ${i}`));

function gaps(s, accountIndex) {
    const ids = appliedFiles(s);
    const g = [];
    let start = 0;
    const last = lastDayOfMonth(s.period || DEFAULT_PERIOD);
    for (let j = 1; j <= last + 1; j++) {
        const missing = j <= last && !ids.some((i) => files[i].accountIndex === accountIndex && files[i].startDay <= j && files[i].endDay >= j);
        if (missing && !start) {
            start = j;
        }
        if (!missing && start) {
            g.push([start, j - 1]);
            start = 0;
        }
    }
    return g;
}

function blocked(s, accountIndex) {
    return (accountIndex === 2 && isPending(s))
        || backlog(s).concat(s.removed).some((i) => ([0, 5, 1].includes(i) && accountIndex === 0)
            || (i === 0 && accountIndex === 1)
            || ([4, 6].includes(i) && accountIndex === 4));
}

function buildRows(s, ids = activeEvents(s)) {
    const x = (i) => ids.includes(i);
    const r = [];
    const add = (id, date, title, accountIndex, amount, category, source, description, kind = '支出') => {
        r.push({ id, date, title, accountIndex, amount, category: s.edits[id] || category, source, description, kind });
    };

    add('l', 4, '巷口面馆', 2, -2200, '餐饮', x(3) ? '手记 + 支付宝' : '手工记录',
        '原备注「工作午餐」保留。' + (x(3) ? '支付宝金额与账户一致，仅增加凭证。' : '等待月账单补证。'));
    add('b', 8, '山间书店', 2, s.decision === 'fix' ? -1800 : -1600, '学习',
        s.decision === 'fix' ? '手记已修正 · 支付宝' : '手工记录',
        '手记 16 元。' + (x(3) ? '账单 18 元，' + (s.decision === 'fix' ? '用户已确认按账单修正。' : s.decision === 'keep' ? '已选择保留原账。' : '等待核对。') : ''));
    if (x(0)) {
        add('c', 6, '青禾百货', 0, -5000, '日用', '招行 + 微信', '订单实付 75 元。银行卡出资 50 元，微信零钱出资 25 元。银行扣款与微信卡端分量只记一次。');
        add('w', 6, '青禾百货', 1, -2500, '日用', '微信 · 组合支付', '同单零钱出资 25 元。另有招行卡支付 50 元。');
    }
    if (x(1)) {
        add('f', 24, '天天基金', 0, -8000, '投资', '招行 · 基金申购', '活期转入天天基金，计入投资本金。修改计划关联不产生新转账。', '转账');
    }
    if (x(5) && x(0)) {
        add('r', 14, '青禾百货退款', 0, 2000, '日用', '招行 · 原路退款', '3 月 6 日原单部分退款，计为负支出。', '退款');
    }
    if (x(4)) {
        add('k', 9, '远行车票', 4, -14000, '出行', '信用卡 · 消费', '按交易日记支出，新增欠款 140 元。');
    }
    if (x(6)) {
        add('u', 19, '车票退款', 4, 5000, '出行', '信用卡 · 退款', '部分退款 50 元，减少欠款。', '退款');
    }
    return r.sort((a, b) => a.date - b.date);
}

const change = (accountIndex, row) => (accountIndex === 3 ? -row.amount : row.amount);
const forAccount = (accountIndex, rows) => rows.filter((r) => r.accountIndex === accountIndex || (accountIndex === 3 && r.id === 'f'));
const net = (s, accountIndex, rows) => forAccount(accountIndex, rows).reduce((v, r) => v + change(accountIndex, r), 0);
const endBalance = (s, accountIndex, rows) => (s.base[accountIndex] == null ? null : s.base[accountIndex] + net(s, accountIndex, rows));
const currentBalance = (s, accountIndex, rows) => {
    const e = endBalance(s, accountIndex, rows);
    return e == null ? null : e - (accountIndex === 0 ? 3000 : 0);
};

function statusKey(s, accountIndex, rows) {
    if (accountIndex === 3) {
        return 'principal';
    }
    if (gaps(s, accountIndex).length) {
        return 'partial-coverage';
    }
    if (blocked(s, accountIndex)) {
        return 'blocked';
    }
    if (s.anchor[accountIndex] == null) {
        return 'need-voucher';
    }
    if (s.base[accountIndex] == null) {
        return 'need-baseline';
    }
    return endBalance(s, accountIndex, rows) === s.anchor[accountIndex] ? 'matches-voucher' : 'differs';
}

function rowChannel(s, r) {
    if (['c', 'w', 'r'].includes(r.id)) {
        return 'wechat';
    }
    if ((r.id === 'l' && activeEvents(s).includes(3)) || (r.id === 'b' && s.decision === 'fix')) {
        return 'alipay';
    }
    if (r.source.includes('手')) {
        return 'manual';
    }
    return 'bank';
}

function rowVerify(s, r) {
    if (r.id === 'b' && isPending(s)) {
        return 'pending';
    }
    return rowChannel(s, r) === 'manual' ? 'manual' : 'voucher';
}

function sourceBatchLabel(s, id) {
    if (id === 'b' && s.decision === 'fix') {
        const b = s.batches.find((x) => x.ids.includes(3));
        return b ? `批次 #${b.seq}` : '手记';
    }
    const ev = eventIdsBy.findIndex((x) => x.includes(id));
    const b = s.batches.find((x) => x.done.includes(ev));
    return b ? `批次 #${b.seq}` : '手记';
}

function buildStatement(s, accountIndex, rows) {
    const last = lastDayOfMonth(s.period || DEFAULT_PERIOD);
    const g = gaps(s, accountIndex);
    const A = s.anchor[accountIndex];
    const B = s.base[accountIndex];
    const E = endBalance(s, accountIndex, rows);
    const rs = forAccount(accountIndex, rows);
    const cut = g.length ? g[g.length - 1][1] + 1 : 1;
    const part = rs.filter((r) => r.date >= cut);
    const plus = part.reduce((v, r) => v + Math.max(0, change(accountIndex, r)), 0);
    const minus = part.reduce((v, r) => v + Math.max(0, -change(accountIndex, r)), 0);
    const calc = blocked(s, accountIndex) || A == null || cut > last ? null : A - plus + minus;
    const delta = A != null && E != null ? A - E : null;
    const suggestion = A != null && !g.length && !blocked(s, accountIndex) ? A - net(s, accountIndex, rows) : null;

    let run = B;
    const statementRows = rs.map((r) => {
        if (run != null) {
            run += change(accountIndex, r);
        }
        return { ...r, runningBalance: run };
    });

    let actionKey = 'match';
    if (g.length) {
        actionKey = 'gap';
    } else if (blocked(s, accountIndex)) {
        actionKey = 'blocked';
    } else if (A == null) {
        actionKey = 'need-voucher';
    } else if (B == null) {
        actionKey = 'suggest';
    } else if (delta) {
        actionKey = 'delta';
    }

    return {
        accountIndex,
        gaps: g,
        cut,
        anchor: A,
        base: B,
        end: E,
        current: currentBalance(s, accountIndex, rows),
        net: net(s, accountIndex, rows),
        plus,
        minus,
        calc,
        delta,
        suggestion,
        actionKey,
        isLiability: accounts[accountIndex].isLiability,
        rows: statementRows,
        afterRows: accountIndex === 0 ? [{ date: 2, title: '社区超市', amount: -3000 }] : [],
        history: s.hist.filter((h) => h.accountIndex === accountIndex),
    };
}

function buildAssets(s, rows) {
    const cash = [0, 1, 2].filter((i) => statusKey(s, i, rows) === 'matches-voucher');
    const cashTotal = cash.reduce((v, i) => v + endBalance(s, i, rows), 0);
    const debt = statusKey(s, 4, rows) === 'matches-voucher' ? endBalance(s, 4, rows) : null;
    const inv = s.values.some((x) => x != null) ? s.values.reduce((v, x) => v + (x || 0), 0) : null;
    const netValue = (cash.length || debt != null || inv != null) ? cashTotal + (inv || 0) - (debt || 0) : null;
    return { cashAccounts: cash, cashTotal, debt, investment: inv, net: netValue, complete: false };
}

function assigned(s, i) {
    return s.alloc.filter((x) => x === i).length * 1200;
}

function buildInvest(s, rows) {
    const v = s.values[0];
    const n = net(s, 3, rows);
    const gainAvailable = v != null && activeEvents(s).includes(1);
    const gain = gainAvailable ? v - 4000 - n : null;
    return {
        products: PRODUCTS,
        values: s.values,
        versions: s.versions,
        gainAvailable,
        gain,
        plans: s.plans,
        others: s.others,
        planNote: s.plan,
        execution: {
            actual: 15600,
            assigned0: assigned(s, 0),
            paid: 7200 - assigned(s, 0),
            failure1: 3600 - assigned(s, 1),
            failure2: 3600 - assigned(s, 2),
            doneCount: Number(assigned(s, 1) === 3600) + Number(assigned(s, 2) === 3600),
            autoSuccessRate: 0,
            completionRate: (assigned(s, 1) === 3600 ? 50 : 0) + (assigned(s, 2) === 3600 ? 50 : 0),
            alloc: s.alloc,
        },
    };
}

function buildSnapshot() {
    const s = state;
    const period = splitPeriod(s.period) || splitPeriod(DEFAULT_PERIOD);
    const rows = buildRows(s);
    const active = activeEvents(s);
    const todo = backlog(s);
    const uncategorized = rows.filter((r) => r.category === '待分类' && !['w', 'r', 'u'].includes(r.id));

    const rowViews = rows.map((r) => {
        const eventId = eventIdsBy.findIndex((x) => x.includes(r.id));
        const batchHit = s.batches.find((b) => b.done.includes(eventId));
        const batchSeq = batchHit ? batchHit.seq : (r.id === 'b' && s.decision === 'fix' ? (s.batches.find((b) => b.ids.includes(3)) || {}).seq ?? null : null);
        return {
            ...r,
            accountName: accounts[r.accountIndex].name,
            channel: rowChannel(s, r),
            verify: rowVerify(s, r),
            sourceBatch: sourceBatchLabel(s, r.id),
            batchSeq,
            categoryEdited: !!s.edits[r.id],
            editableCategory: ['c', 'w', 'k', 'l', 'b'].includes(r.id),
            eventId,
        };
    });

    const statement = accounts.map((a) => buildStatement(s, a.index, rows));
    const assets = buildAssets(s, rows);

    return {
        meta: {
            month: period.month,
            year: period.year,
            period: s.period,
            accounts: accounts.map((a) => ({ ...a })),
            products: PRODUCTS,
        },
        state: {
            seq: s.seq,
            anchor: s.anchor,
            base: s.base,
            decision: s.decision,
            edits: s.edits,
            plan: s.plan,
            rules: s.rules,
            hist: s.hist,
            removed: s.removed,
            values: s.values,
            versions: s.versions,
            alloc: s.alloc,
            plans: s.plans,
            others: s.others,
            bind: s.bind,
            off: s.off,
            hide: s.hide,
        },
        view: {
            appliedFiles: appliedFiles(s),
            pending: isPending(s),
            rows: rowViews,
            accounts: accounts.map((a) => ({
                ...a,
                net: net(s, a.index, rows),
                current: currentBalance(s, a.index, rows),
                end: endBalance(s, a.index, rows),
                anchor: s.anchor[a.index],
                base: s.base[a.index],
                statusKey: statusKey(s, a.index, rows),
                gapCount: gaps(s, a.index).length,
            })),
            coverage: [0, 1, 2, 4].map((a) => ({
                accountIndex: a,
                name: accounts[a].name,
                gaps: gaps(s, a),
                fileNames: currentFileNames(s, appliedFiles(s).filter((i) => files[i].accountIndex === a)),
            })),
            statement,
            review: {
                conflict: {
                    pending: isPending(s),
                    decision: s.decision,
                    eventId: eventIdOf(7),
                    handAmount: -1600,
                    billAmount: -1800,
                    diff: 200,
                },
                todo: todo.map((i) => ({
                    index: i,
                    eventId: eventIdOf(i),
                    name: eventNames[i],
                    dependsOn: dep(i),
                    waitingOriginal: dep(i) >= 0 && !active.includes(dep(i)),
                    failed: s.batches.some((b) => b.fail.includes(i)),
                    canResume: !(dep(i) >= 0 && !active.includes(dep(i))),
                })),
                uncategorized: uncategorized.map((r) => ({ ...r, accountName: accounts[r.accountIndex].name })),
            },
            batches: s.batches.slice().reverse().map((b) => ({
                seq: b.seq,
                ids: b.ids,
                fileNames: b.fileNames || currentFileNames(s, b.ids),
                newRows: b.done.filter((i) => i !== 3).reduce((v, i) => v + eventIdsBy[i].length, 0),
                mergeCount: b.merge,
                counts: { done: b.done.length, fail: b.fail.length, wait: b.wait.length, removed: b.removed.length },
                doneEvents: b.done.map((i) => ({ index: i, name: eventNames[i], protect: protect(s, i, b) })),
                failEvents: b.fail.map((i) => ({ index: i, name: eventNames[i] })),
                waitEvents: b.wait.map((i) => ({ index: i, name: eventNames[i] })),
                removedEvents: b.removed.map((i) => ({ index: i, name: eventNames[i] })),
            })),
            stats: {
                dailyTotal: -rows.filter((r) => r.kind !== '转账').reduce((v, r) => v + r.amount, 0),
                categories: [...new Set(rows.filter((r) => r.kind !== '转账').map((r) => r.category))].map((c) => ({
                    category: c,
                    amount: -rows.filter((r) => r.kind !== '转账' && r.category === c).reduce((v, r) => v + r.amount, 0),
                })),
                investmentNet: net(s, 3, rows),
                assets,
            },
            home: {
                assets,
                todoCount: todo.length + (isPending(s) ? 1 : 0) + uncategorized.length,
            },
            invest: buildInvest(s, rows),
            settings: {
                bindings: [
                    { label: '微信银行卡支付', value: '招行储蓄卡' },
                    { label: '微信余额支付', value: '微信零钱' },
                    { label: '支付宝账户', value: '余额 / 花呗 / 余额宝' },
                ],
                thirdParty: { label: '第三方存管 · 唯一券商', bound: s.bind, value: s.bind ? '中信建投 · 已确认' : null, broker: '中信建投' },
                rules: Object.entries(s.rules).map(([merchant, category]) => ({ merchant, category })),
                modelSuggestionOff: s.off,
            },
        },
    };
}

function protect(s, i, b) {
    if (([0, 1, 5].includes(i) && s.base[0] != null) || ([4, 6].includes(i) && s.base[4] != null)) {
        return '期初基准依赖';
    }
    if (i === 1 && s.plan) {
        return '已关联计划';
    }
    if (eventIdsBy[i].some((k) => s.edits[k])) {
        return '分类已编辑';
    }
    const j = i === 0 ? 5 : i === 4 ? 6 : -1;
    if (j >= 0 && activeEvents(s).includes(j) && (!b.done.includes(j) || protect(s, j, b))) {
        return '存在受保护的退款引用';
    }
    return '';
}

function preview(s, payload) {
    const picks = payload.picks || [];
    const selected = payload.selected || [];
    const failure = !!payload.failure;
    const work = picks.filter((i) => !hasFile(s, i) && i !== 2).flatMap((i) => (i === 4 ? [4, 6] : [i]));

    const data = [
        work.filter((i) => i !== 3),
        work.filter((i) => i === 3),
        work.includes(3) ? [7] : [],
        [...(work.includes(3) ? [8] : []), ...picks.filter((i) => hasFile(s, i)).map((i) => 9 + i)],
    ];

    const currentRows = buildRows(s, activeEvents(s));
    const currentIds = new Set(currentRows.map((r) => r.id));
    const proposedRows = buildRows(s, [...activeEvents(s), ...selected]).filter((r) => !currentIds.has(r.id));
    const bad = selected.some((i) => dep(i) >= 0 && ![...selected, ...activeEvents(s)].includes(dep(i)));

    const impact = accounts
        .map((a) => ({ accountIndex: a.index, accountName: a.name, net: net(s, a.index, proposedRows) }))
        .filter((x) => x.net !== 0);

    const items = (indices) => indices.map((i) => ({
        index: i,
        name: i < eventNames.length ? eventNames[i] : (files[i - 9] ? files[i - 9].name : `事件 ${i}`),
        description: i < eventDescriptions.length ? eventDescriptions[i] : '已处理过的文件，不重复入账。',
        selectable: i === 0 || i === 1 || i === 3 || i === 4 || i === 5 || i === 6,
        editable: i === 0 || i === 4,
    }));

    return {
        work,
        groups: data.map((arr, gi) => ({ key: ['new', 'merge', 'question', 'ignore'][gi], items: items(arr) })),
        counts: {
            total: selected.length,
            newRows: proposedRows.length,
            merge: selected.includes(3) ? 1 : 0,
            question: data[2].length,
            work: work.length,
        },
        proposedRows: proposedRows.map((r) => ({ ...r, accountName: accounts[r.accountIndex].name })),
        impact,
        bad,
        failureAllowed: selected.includes(0),
        canCommit: selected.length > 0 && !bad,
    };
}

function postEvent(s, b, i) {
    if (activeEvents(s).includes(i)) {
        return;
    }
    b.done.push(i);
    if (i === 3) {
        b.merge = 1;
    } else {
        b.rows.push(...eventIdsBy[i]);
    }
    if (b.draft[i]) {
        const targets = [...eventIdsBy[i], i === 0 ? 'r' : 'u'];
        for (const id of targets) {
            s.edits[id] = b.draft[i];
        }
    }
}

function commit(payload) {
    const s = state;
    const picks = payload.picks || [];
    const selected = payload.selected || [];
    const draft = payload.draft || {};
    const failure = !!payload.failure;
    const work = picks.filter((i) => !hasFile(s, i) && i !== 2).flatMap((i) => (i === 4 ? [4, 6] : [i]));
    const fail = failure && selected.includes(0) ? [0] : [];
    const wait = work.filter((i) => !selected.includes(i) || fail.includes(dep(i)));
    const b = {
        seq: ++s.seq,
        ids: picks.filter((i) => !hasFile(s, i)),
        done: [],
        wait,
        fail,
        queue: selected.filter((i) => !wait.includes(i) && !fail.includes(i)),
        rows: [],
        merge: 0,
        draft,
        removed: [],
    };
    s.batches.push(b);
    for (const i of b.queue) {
        postEvent(s, b, i);
    }
    delete b.queue;
}

function resumeEvent(i) {
    const s = state;
    for (const b of s.batches) {
        if (b.wait.includes(i) || b.fail.includes(i)) {
            if (dep(i) >= 0 && !activeEvents(s).includes(dep(i))) {
                return;
            }
            b.wait = b.wait.filter((x) => x !== i);
            b.fail = b.fail.filter((x) => x !== i);
            postEvent(s, b, i);
            return;
        }
    }
}

function retryAll() {
    const s = state;
    for (const b of s.batches) {
        for (const i of [...b.fail]) {
            resumeEvent(i);
        }
    }
}

function editCategory(payload) {
    const s = state;
    const ids = payload.ids || [];
    for (const id of ids) {
        s.edits[id] = payload.category;
    }
    if (payload.ruleMerchant) {
        s.rules[payload.ruleMerchant] = payload.category;
    }
}

function setAnchor(payload) {
    const s = state;
    const accountIndex = payload.accountIndex;
    const value = Number(payload.value);
    if (!/^-?\d{1,8}(\.\d{1,2})?$/.test(String(payload.value))) {
        return { ok: false, error: '请检查金额、小数位数及欠款方向' };
    }
    const rows = buildRows(s);
    if (accountIndex === 4 && value * 100 < net(s, 4, rows)) {
        return { ok: false, error: '请检查金额、小数位数及欠款方向' };
    }
    s.anchor[accountIndex] = Math.round(value * 100);
    return { ok: true };
}

function applyBase(payload) {
    const s = state;
    const accountIndex = payload.accountIndex;
    s.hist.push({ accountIndex, value: payload.value, old: s.base[accountIndex], reason: payload.reason, anchor: s.anchor[accountIndex] });
    s.base[accountIndex] = payload.value;
}

function storeValues(values) {
    const s = state;
    if (!Array.isArray(values) || !values.some((x) => x != null)) {
        return { ok: false, error: '请填写非负金额，最多两位小数' };
    }
    for (const v of values) {
        if (v != null && (!/^\d{1,8}(\.\d{1,2})?$/.test(String(v)))) {
            return { ok: false, error: '请填写非负金额，最多两位小数' };
        }
    }
    s.values = values.map((x, i) => (x ? Math.round(Number(x) * 100) : s.values[i]));
    s.versions.push(s.values.slice());
    return { ok: true };
}

function changePlan(payload) {
    const s = state;
    const amount = Number(payload.amount);
    if (!/^\d{1,7}(\.\d{1,2})?$/.test(String(payload.amount)) || amount <= 0) {
        return { ok: false, error: '请填写有效正金额' };
    }
    s.plans = [s.plans[0], {
        amount: Math.round(amount * 100),
        frequency: payload.frequency || '每日',
        effectiveDate: `${shiftPeriod(s.period, 1).slice(5, 7)}/01`,
    }];
    return { ok: true };
}

function addPlan(payload) {
    const s = state;
    const amount = Number(payload.amount);
    if (!/^\d{1,7}(\.\d{1,2})?$/.test(String(payload.amount)) || amount <= 0) {
        return { ok: false, error: '请填写有效正金额' };
    }
    s.others.push({ product: payload.product, frequency: payload.frequency || '每日', amount: Math.round(amount * 100) });
    return { ok: true };
}

function assign(payload) {
    const s = state;
    const index = payload.index;
    const target = payload.target;
    if (target && assigned(s, target) >= 3600) {
        return { ok: false, error: '该项已足额，请选择另一项' };
    }
    s.alloc[index] = target;
    return { ok: true };
}

function undoBatch(payload) {
    const s = state;
    const b = s.batches.find((x) => x.seq === payload.batchSeq);
    if (!b) {
        return { ok: false, error: '批次不存在' };
    }
    const ids = payload.eventIds || [];
    if (!ids.length || ids.some((i) => protect(s, i, b) || activeEvents(s).some((j) => dep(j) === i && !ids.includes(j)))) {
        return { ok: false, error: '请选择可撤销事件并包含关联退款' };
    }
    b.done = b.done.filter((i) => !ids.includes(i));
    b.removed.push(...ids);
    s.removed.push(...ids);
    return { ok: true };
}

function reopenBatch(payload) {
    const s = state;
    const b = s.batches.find((x) => x.seq === payload.batchSeq);
    if (!b) {
        return { ok: false, error: '批次不存在' };
    }
    s.removed = s.removed.filter((i) => !b.removed.includes(i));
    b.wait.push(...b.removed);
    b.removed = [];
}

// ============ 正式批次接口（mock 后端实现） ============
// 导入流程对齐真实契约：创建批次 → 上传任意文件 → 分析 → 预览 → 提交 → 进度/重试。
// mock 不读取文件内容：解析结果来自 tests/mock/reconciliation-demo.json；任意文件按来源类型依次占用示例角色。

const fail = (status, message, code) => ({
    error: {
        status,
        message,
        code: code || (status === 404 ? 40400 : status === 409 ? 40900 : 40000),
    },
});

const done = (result) => ({ result });

const CATEGORY_NAME_TO_ID = { '餐饮': '301', '购物': '302', '日用': '303', '学习': '304', '出行': '305', '待分类': '306' };
const SLOT_SOURCE = { 0: 'savings', 1: 'savings', 2: 'wechat', 3: 'alipay', 4: 'card', 5: 'savings' };
const ROW_NATIVE_ID = { c: 9001, w: 9002, f: 9003, l: 9004, k: 9005, r: 9006, u: 9007, b: 9008 };

const eventIdOf = (index) => `evt-${index}`;
const eventIndexOf = (eventId) => {
    const m = /^evt-(\d+)$/.exec(String(eventId || ''));
    return m ? Number(m[1]) : -1;
};

function rowComponents(s, index) {
    const rows = buildRows(s);
    return (eventIdsBy[index] || [])
        .map((id) => rows.find((r) => r.id === id))
        .filter(Boolean)
        .map((r) => ({
            accountId: accounts[r.accountIndex].id,
            categoryId: CATEGORY_NAME_TO_ID[r.category] || '0',
            sourceAmount: r.amount,
            description: r.title,
        }));
}

function buildPreviewEvents(s, batch, p) {
    const events = [];
    for (const g of p.groups) {
        for (const it of g.items) {
            const i = it.index;
            const slot = i >= 9 ? i - 9 : null;
            const components = rowComponents(s, i);
            const rowCount = g.key === 'new' ? (eventIdsBy[i] || []).length : 0;
            events.push({
                eventId: eventIdOf(i),
                group: g.key,
                time: periodDate(batch.period, EVENT_DAYS[i] || 1),
                source: EVENT_SOURCES[i] || (slot != null ? SLOT_SOURCE[slot] : 'savings'),
                description: it.description,
                amount: EVENT_AMOUNTS[i] != null ? EVENT_AMOUNTS[i] : 0,
                accountId: EVENT_ACCOUNT_IDS[i] || (slot != null ? accounts[files[slot].accountIndex].id : accounts[0].id),
                categoryId: EVENT_CATEGORY_IDS[i] || '0',
                confidence: 95,
                reason: (g.key === 'question' || g.key === 'ignore') ? it.description : undefined,
                name: it.name,
                category: EVENT_CATEGORY_NAMES[i] || '',
                selectable: !!it.selectable,
                editableCategory: !!it.editable,
                index: i,
                newRowCount: rowCount,
                components,
                dependsOn: dep(i) >= 0 ? eventIdOf(dep(i)) : undefined,
                dependencyReady: dep(i) < 0 || activeEvents(s).includes(dep(i)),
                note: g.key === 'ignore' ? '已处理过的文件，不重复入账。' : undefined,
            });
        }
    }
    return events;
}

function eventCounts(events) {
    const counts = { total: events.length, new: 0, merge: 0, question: 0, ignore: 0 };
    for (const e of events) {
        counts[e.group] += 1;
    }
    return counts;
}

function buildParsedFiles(batch) {
    return batch.files.map((f) => {
        const kind = f.kind || inferKind(f.name);
        const roleIndex = f.slot != null ? f.slot : KIND_ROLES[kind][0];
        const meta = SLOT_META[roleIndex] || SLOT_META[0];
        const role = files[roleIndex] || files[0];
        const period = batch.period;
        const last = lastDayOfMonth(period);
        const rangeStart = f.rangeStart || role.rangeStart || `${period}-01`;
        const rangeEnd = f.rangeEnd || role.rangeEnd || `${period}-${day(last)}`;
        return {
            fileId: f.fileId,
            name: f.name,
            kind,
            declaredRange: `${rangeStart} ~ ${rangeEnd}`,
            range: `${rangeStart} ~ ${rangeEnd}`,
            rangeStart,
            rangeEnd,
            template: meta.template,
            pages: meta.pages,
            count: f.status === 'error' ? 0 : meta.count,
            total: f.status === 'error' ? '0.00' : meta.total,
            status: f.status || 'ok',
            error: f.error || undefined,
            duplicate: !!f.duplicate,
            note: f.duplicate ? '与已导入文件内容重复，不重复入账。' : undefined,
        };
    });
}

function buildCoverage(batch) {
    const s = state;
    const ids = new Set([...appliedFiles(s), ...(batch.picks || [])]);
    const period = batch.period;
    const last = lastDayOfMonth(period);
    const wanted = new Set((batch.accountIds && batch.accountIds.length ? batch.accountIds : accounts.map((a) => a.id)));
    const rolesByAccount = { 0: [0, 5, 1], 1: [2], 2: [3], 3: [0, 5, 1], 4: [4] };
    const cells = accounts
        .filter((a) => wanted.has(a.id))
        .map((a) => {
            const roles = rolesByAccount[a.index] || [];
            const covered = roles.filter((r) => ids.has(r));
            if (a.index === 3) {
                const complete = [0, 5, 1].every((r) => ids.has(r));
                return {
                    accountId: a.id,
                    accountName: a.name,
                    status: complete ? 'confirmed_zero' : (covered.length ? 'partial' : 'missing'),
                    note: complete ? '本月已核实无投资流水' : '需先覆盖储蓄卡完整月度账单',
                };
            }
            if (covered.length === 0) {
                return { accountId: a.id, accountName: a.name, status: 'missing', note: '未提供账单' };
            }
            const complete = roles.every((r) => ids.has(r));
            return {
                accountId: a.id,
                accountName: a.name,
                status: complete ? 'complete' : 'partial',
                note: complete ? undefined : `覆盖 ${covered.map((r) => `${day(files[r].startDay)}–${day(Math.min(files[r].endDay, last))}`).join('、')}`,
            };
        });
    return {
        period,
        cells,
        crossMonthCandidates: ids.has(4) ? [shiftPeriod(period, -1), shiftPeriod(period, 1)] : [],
    };
}

function batchError(batchId) {
    if (!state.openBatch || state.openBatch.batchId !== batchId) {
        return fail(404, '批次不可见');
    }
    return null;
}

export function createReconciliationBatch() {
    const s = state;
    const batchId = `batch-${++s.nextBatch}`;
    s.openBatch = {
        batchId,
        period: s.period || DEFAULT_PERIOD,
        accountIds: [],
        files: [],
        picks: [],
        rev: 0,
        analyzed: false,
        events: [],
    };
    return done({ batchId });
}

export function uploadReconciliationFile(payload) {
    const s = state;
    const err = batchError(payload.batchId);
    if (err) {
        return err;
    }
    const b = s.openBatch;
    if (!payload.fileId) {
        return fail(400, '缺少 fileId');
    }
    const existing = b.files.findIndex((f) => f.fileId === payload.fileId);
    const file = {
        fileId: payload.fileId,
        name: payload.name || payload.fileId,
        size: Number(payload.size) || 0,
        kind: inferKind(payload.name || payload.fileId, payload.kind),
        status: 'ok',
        slot: null,
    };
    if (existing >= 0) {
        b.files[existing] = file;
    } else {
        b.files.push(file);
    }
    b.analyzed = false;
    return done({ batchId: payload.batchId, fileId: payload.fileId });
}

export function analyzeReconciliationBatch(payload) {
    const s = state;
    const err = batchError(payload.batchId);
    if (err) {
        return err;
    }
    const b = s.openBatch;
    const period = b.period || s.period || DEFAULT_PERIOD;
    if (!splitPeriod(period)) {
        return fail(400, '期间格式应为 YYYY-MM');
    }
    b.period = period;
    b.accountIds = Array.isArray(payload.accountIds) ? payload.accountIds : [];
    b.rev += 1;

    const allowed = new Set(Array.isArray(payload.fileIds) && payload.fileIds.length ? payload.fileIds : b.files.map((f) => f.fileId));
    const used = new Set(appliedFiles(s));
    for (const f of b.files) {
        f.kind = inferKind(f.name, f.kind);
        f.slot = null;
        f.error = null;
        f.duplicate = false;
        if (!allowed.has(f.fileId)) {
            continue;
        }
        if (isBrokenFileName(f.name)) {
            const meta = SLOT_META[KIND_ROLES[f.kind][0]];
            f.status = 'error';
            f.error = `第 ${Math.max(1, meta.pages - 1)} 页解析失败（正文缺失，请重传完整文件）`;
            continue;
        }
        const roles = KIND_ROLES[f.kind];
        const free = roles.find((r) => !used.has(r));
        if (free != null) {
            f.slot = free;
            used.add(free);
        } else {
            f.slot = roles[0];
            f.duplicate = true;
        }
        f.status = 'ok';
    }

    b.picks = [...new Set(b.files
        .filter((f) => f.status === 'ok' && f.slot != null && allowed.has(f.fileId))
        .map((f) => f.slot))];
    const base = preview(s, { picks: b.picks, selected: [], failure: false });
    const defaultSelected = base.groups
        .filter((g) => g.key === 'new' || g.key === 'merge')
        .flatMap((g) => g.items.filter((it) => it.selectable).map((it) => it.index));
    b.previewData = preview(s, { picks: b.picks, selected: defaultSelected, failure: false });
    b.events = buildPreviewEvents(s, b, b.previewData);
    b.analyzed = true;
    return done({ batchId: b.batchId, jobId: `job-${b.batchId}`, batchRev: b.rev });
}

export function getReconciliationPreview(query) {
    const s = state;
    const batchId = query.batchId;
    const err = batchError(batchId);
    if (err) {
        return err;
    }
    const b = s.openBatch;
    if (!b.analyzed) {
        return fail(404, '预览不可见');
    }
    if (query.previewRev != null && Number(query.previewRev) !== b.rev) {
        return fail(409, '预览版本已变化，请重新分析');
    }
    const p = b.previewData;
    return done({
        batchId: b.batchId,
        previewRev: b.rev,
        sourceCount: b.files.length,
        counts: eventCounts(b.events),
        files: buildParsedFiles(b),
        events: b.events,
        coverage: buildCoverage(b),
        nextCursor: undefined,
        summary: {
            newRows: p.proposedRows.length,
            accountImpacts: p.impact.map((x) => ({
                accountId: accounts[x.accountIndex].id,
                accountName: x.accountName,
                net: x.net,
            })),
            bad: p.bad,
        },
    });
}

function commandSignature(payload) {
    return JSON.stringify({
        batchId: payload.batchId,
        previewRev: payload.previewRev,
        eventIds: [...(payload.eventIds || [])].sort(),
    });
}

function transactionIdsOf(indices) {
    const ids = [];
    for (const i of indices) {
        for (const rowId of (eventIdsBy[i] || [])) {
            if (ROW_NATIVE_ID[rowId] && !ids.includes(String(ROW_NATIVE_ID[rowId]))) {
                ids.push(String(ROW_NATIVE_ID[rowId]));
            }
        }
    }
    return ids;
}

function makeCommand(s, payload, items) {
    const counts = { total: items.length, queued: 0, running: 0, waiting: 0, failed: 0, stale: 0, stopped: 0, succeeded: 0 };
    for (const item of items) {
        counts[item.state] = (counts[item.state] || 0) + 1;
    }
    return {
        commandId: `cmd-${++s.nextCommand}`,
        requestId: payload.requestId,
        batchId: payload.batchId,
        state: counts.failed || counts.waiting || counts.stale ? 'partial' : 'completed',
        counts,
        items,
    };
}

export function commitReconciliationBatch(payload) {
    const s = state;
    if (!payload.requestId || !payload.batchId || !Array.isArray(payload.eventIds)) {
        return fail(400, '缺少提交参数');
    }
    const signature = commandSignature(payload);
    const previous = s.commands[payload.requestId];
    if (previous) {
        if (previous.signature === signature) {
            return done(previous.command);
        }
        return fail(409, '请求号冲突');
    }

    const err = batchError(payload.batchId);
    if (err) {
        const committed = s.batches.find((b) => b.batchId === payload.batchId);
        if (!committed) {
            return err;
        }
        const items = payload.eventIds.map((eventId) => ({
            eventId,
            state: 'succeeded',
            reused: true,
            transactionIds: transactionIdsOf([eventIndexOf(eventId)].filter((i) => i >= 0)),
        }));
        const command = makeCommand(s, payload, items);
        s.commands[payload.requestId] = { signature, command };
        return done(command);
    }
    const b = s.openBatch;
    if (!b.analyzed) {
        return fail(400, '批次尚未分析');
    }
    if (Number(payload.previewRev) !== b.rev) {
        return fail(409, '预览版本已变化，请重新分析');
    }
    if (payload.fileRanges != null) {
        if (!Array.isArray(payload.fileRanges)) {
            return fail(400, '流水范围格式错误');
        }
        for (const range of payload.fileRanges) {
            if (!range || typeof range.fileId !== 'string'
                || !isValidDateValue(range.start) || !isValidDateValue(range.end)
                || range.start > range.end) {
                return fail(400, '流水范围须为合法日期且开始日期不能晚于结束日期');
            }
            const file = b.files.find((f) => f.fileId === range.fileId);
            if (!file) {
                return fail(404, '文件不可见');
            }
            file.rangeStart = range.start;
            file.rangeEnd = range.end;
        }
    }
    const indices = [];
    const items = [];
    for (const eventId of payload.eventIds) {
        const i = eventIndexOf(eventId);
        const event = b.events.find((e) => e.eventId === eventId);
        if (!event || !event.selectable) {
            items.push({ eventId, state: 'stale', reused: false, transactionIds: [], reason: '事件已变化' });
            continue;
        }
        if (event.dependsOn && !payload.eventIds.includes(event.dependsOn) && !activeEvents(s).includes(eventIndexOf(event.dependsOn))) {
            items.push({ eventId, state: 'waiting', reused: false, transactionIds: [], reason: '等待原交易先入账' });
            continue;
        }
        indices.push(i);
        items.push({ eventId, state: 'succeeded', reused: false, transactionIds: transactionIdsOf([i]) });
    }
    if (indices.length) {
        const existing = new Set(activeEvents(s));
        const additions = indices.filter((i) => !existing.has(i));
        if (additions.length) {
            const before = s.batches.length;
            commit({
                picks: b.picks,
                selected: additions,
                draft: {},
                failure: false,
            });
            const committed = s.batches[before];
            if (committed) {
                committed.batchId = b.batchId;
                committed.period = b.period;
                committed.fileNames = b.files.map((f) => f.name);
                committed.sourceFiles = b.files.map((f) => ({
                    fileId: f.fileId,
                    name: f.name,
                    kind: f.kind,
                    slot: f.slot,
                    rangeStart: f.rangeStart,
                    rangeEnd: f.rangeEnd,
                }));
                for (const f of b.files) {
                    if (f.slot != null) {
                        s.fileNames[f.slot] = f.name;
                    }
                }
            }
        }
    }
    const command = makeCommand(s, payload, items);
    s.commands[payload.requestId] = { signature, command };
    s.openBatch = null;
    return done(command);
}

export function getReconciliationProgress(query) {
    const s = state;
    const requestId = query.requestId;
    const commandId = query.commandId;
    if ((requestId && commandId) || (!requestId && !commandId)) {
        return fail(400, 'requestId 与 commandId 须传且只传一个');
    }
    for (const rec of Object.values(s.commands)) {
        if ((requestId && rec.command.requestId === requestId) || (commandId && rec.command.commandId === commandId)) {
            return done(rec.command);
        }
    }
    return fail(404, '命令不存在');
}

export function retryReconciliationBatch(payload) {
    const s = state;
    if (!payload.requestId || !payload.commandId || !Array.isArray(payload.eventIds)) {
        return fail(400, '缺少重试参数');
    }
    const previous = Object.values(s.commands).find((rec) => rec.command.commandId === payload.commandId);
    if (!previous) {
        return fail(404, '命令不存在');
    }
    const items = payload.eventIds.map((eventId) => ({
        eventId,
        state: 'succeeded',
        reused: true,
        transactionIds: transactionIdsOf([eventIndexOf(eventId)].filter((i) => i >= 0)),
    }));
    const command = makeCommand(s, { ...payload, batchId: previous.command.batchId }, items);
    s.commands[payload.requestId] = { signature: JSON.stringify(payload), command };
    return done(command);
}

// ============ P3–P10 正式操作接口（mock 后端实现） ============

const accountIndexById = (accountId) => accounts.findIndex((a) => a.id === accountId);

export function resolveReconciliationEvent(payload) {
    const s = state;
    switch (payload.action) {
        case 'fix':
            s.decision = 'fix';
            return done({ eventId: payload.eventId, resolved: true });
        case 'keep':
            s.decision = 'keep';
            return done({ eventId: payload.eventId, resolved: true });
        case 'resume':
        case 'retry': {
            const index = Number.isInteger(payload.eventIndex) ? payload.eventIndex : eventIndexOf(payload.eventId);
            if (index < 0) {
                return fail(400, '事件不存在');
            }
            resumeEvent(index);
            return done({ eventId: eventIdOf(index), resolved: true });
        }
        default:
            return fail(400, '未知事件操作');
    }
}

export function retryReviewEvents() {
    retryAll();
    return done({ retried: true });
}

export function editTransactionCategory(payload) {
    if (!Array.isArray(payload.transactionIds) || payload.transactionIds.length === 0 || !payload.category) {
        return fail(400, '缺少分类参数');
    }
    editCategory({ ids: payload.transactionIds, category: payload.category, ruleMerchant: payload.saveRule ? payload.ruleMerchant : undefined });
    return done({ updated: payload.transactionIds.length });
}

export function setClosingAnchor(payload) {
    const index = accountIndexById(payload.accountId);
    if (index < 0) {
        return fail(404, '账户不可见');
    }
    const result = setAnchor({ accountIndex: index, value: payload.amount });
    if (!result.ok) {
        return fail(400, result.error);
    }
    return done({ accountId: payload.accountId, anchor: state.anchor[index] });
}

export function getOpeningPreview(payload) {
    const s = state;
    const index = accountIndexById(payload.accountId);
    if (index < 0) {
        return fail(404, '账户不可见');
    }
    const st = buildStatement(s, index, buildRows(s));
    if (st.suggestion == null) {
        return fail(400, st.gaps.length ? '仍有未覆盖日期，无法推算期初' : '缺少期末凭证或存在未决金额，无法推算期初');
    }
    s.openingPreviews = s.openingPreviews || {};
    const version = `pv-${++s.nextPreview}`;
    s.openingPreviews[payload.accountId] = { version, suggestion: st.suggestion, base: st.base };
    return done({
        accountId: payload.accountId,
        period: s.period,
        previewVersion: version,
        base: st.base,
        suggestion: st.suggestion,
        calc: st.calc,
        cut: st.cut,
        gaps: st.gaps,
        anchor: st.anchor,
        end: st.end,
        current: st.current,
        affectedRows: st.rows.length,
    });
}

export function confirmOpening(payload) {
    const s = state;
    const index = accountIndexById(payload.accountId);
    if (index < 0) {
        return fail(404, '账户不可见');
    }
    const preview = s.openingPreviews && s.openingPreviews[payload.accountId];
    if (!preview || preview.version !== payload.previewVersion) {
        return fail(409, '期初建议版本已变化，请重新预览');
    }
    const st = buildStatement(s, index, buildRows(s));
    applyBase({
        accountIndex: index,
        value: payload.baseline != null ? Number(payload.baseline) : st.suggestion,
        reason: payload.reason || (st.base == null ? '期末反推' : '已核实原期初错误'),
    });
    delete s.openingPreviews[payload.accountId];
    return done({ accountId: payload.accountId, base: state.base[index] });
}

export function getUndoPreview(payload) {
    const s = state;
    const b = s.batches.find((x) => x.seq === payload.batchSeq);
    if (!b) {
        return fail(404, '批次不存在');
    }
    const events = b.done.map((i) => ({ index: i, eventId: eventIdOf(i), name: eventNames[i], protect: protect(s, i, b) }));
    return done({
        batchSeq: b.seq,
        events,
        removable: events.filter((e) => !e.protect).map((e) => e.eventId),
        protectedCount: events.filter((e) => e.protect).length,
    });
}

export function undoBatchAction(payload) {
    const eventIds = (payload.eventIds || [])
        .map((x) => (typeof x === 'number' ? x : eventIndexOf(x)))
        .filter((i) => i >= 0);
    const result = undoBatch({ batchSeq: payload.batchSeq, eventIds });
    if (!result.ok) {
        return fail(409, result.error);
    }
    return done({ batchSeq: payload.batchSeq, undone: (payload.eventIds || []).length });
}

export function reopenBatchAction(payload) {
    const s = state;
    const b = s.batches.find((x) => x.seq === payload.batchSeq);
    if (!b) {
        return fail(404, '批次不存在');
    }
    reopenBatch(payload);
    return done({ batchSeq: payload.batchSeq });
}

export function storeValuations(payload) {
    const result = storeValues(payload.values || []);
    if (!result.ok) {
        return fail(400, result.error);
    }
    return done({ values: state.values });
}

export function saveInvestPlan(payload) {
    const result = payload.mode === 'add'
        ? addPlan(payload)
        : changePlan(payload);
    if (!result.ok) {
        return fail(400, result.error);
    }
    return done({ plans: state.plans, others: state.others });
}

export function setInvestPlanNote(payload) {
    state.plan = payload.note || '';
    return done({ note: state.plan });
}

export function setInvestAllocations(payload) {
    if (Array.isArray(payload.alloc)) {
        state.alloc = payload.alloc.slice();
        return done({ alloc: state.alloc });
    }
    const result = assign(payload);
    if (!result.ok) {
        return fail(400, result.error);
    }
    return done({ alloc: state.alloc });
}

export function bindBrokerAccount() {
    state.bind = true;
    return done({ bound: true });
}

export function removeMerchantRule(payload) {
    delete state.rules[payload.merchant];
    return done({ removed: true });
}

export function setModelSuggestion(payload) {
    if (payload.off != null) {
        state.off = !!payload.off;
    } else {
        state.off = !state.off;
    }
    return done({ off: state.off });
}

// ============ 原生账本投影（供原生交易/账户页回读） ============
// 导入提交后，原生交易列表与账户余额都由同一份对账账本生成。

const NATIVE_OPENING = [60000, 9000, 10000, 4000, 36000];

function nativeTransactionOfRow(row, id, period) {
    const time = periodDate(period, row.date);
    const isTransfer = row.id === 'f';
    const type = isTransfer ? 4 : (row.amount > 0 ? 2 : 3);
    const categoryId = isTransfer ? '401' : (type === 2 ? '201' : (CATEGORY_NAME_TO_ID[row.category] || '306'));
    const sourceAccountId = accounts[row.accountIndex].id;
    const destinationAccountId = isTransfer ? '13' : '0';
    const amount = isTransfer ? Math.abs(row.amount) : row.amount;

    return {
        id: String(id),
        timeSequenceId: String(time * 1000 + Number(id)),
        type,
        categoryId,
        time,
        utcOffset: 480,
        sourceAccountId,
        destinationAccountId,
        sourceAmount: amount,
        destinationAmount: isTransfer ? amount : 0,
        hideAmount: false,
        tagIds: [],
        comment: row.title,
        editable: true,
    };
}

export function getNativeTransactions() {
    const s = state;
    const period = s.period || DEFAULT_PERIOD;
    const rows = buildRows(s);
    const transactions = rows.map((row, index) => nativeTransactionOfRow(
        row,
        ROW_NATIVE_ID[row.id] || (9100 + index),
        period
    ));

    // 期后一笔已知消费：影响当前余额，但不属于当前对账期间。
    const next = shiftPeriod(period, 1);
    const futureTime = periodDate(next, 2);
    transactions.push({
        id: '9009',
        timeSequenceId: String(futureTime * 1000 + 9009),
        type: 3,
        categoryId: '303',
        time: futureTime,
        utcOffset: 480,
        sourceAccountId: '11',
        destinationAccountId: '0',
        sourceAmount: -3000,
        destinationAmount: 0,
        hideAmount: false,
        tagIds: [],
        comment: '社区超市',
        editable: true,
    });

    return transactions.sort((a, b) => a.time - b.time || Number(a.id) - Number(b.id));
}

export function getNativeAccountBalances() {
    const s = state;
    const rows = buildRows(s);
    const balances = {};
    accounts.forEach((a, index) => {
        let balance = NATIVE_OPENING[index] + net(s, index, rows);
        if (index === 0) {
            balance -= 3000;
        }
        balances[a.id] = balance;
    });
    return balances;
}

function accountEffectOfTx(tx, accountId) {
    if (tx.type === 4) {
        if (tx.sourceAccountId === accountId) {
            return -tx.sourceAmount;
        }
        if (tx.destinationAccountId === accountId) {
            return tx.destinationAmount;
        }
        return 0;
    }
    return tx.sourceAccountId === accountId ? tx.sourceAmount : 0;
}

const formatCents = (cents) => (cents / 100).toFixed(2);

export function getNativeReconciliationStatement(accountId, startTime, endTime) {
    const accountIndex = accountIndexById(accountId);
    if (accountIndex < 0) {
        return null;
    }
    const all = getNativeTransactions();
    let openingBalance = NATIVE_OPENING[accountIndex];
    for (const tx of all) {
        if (tx.time < startTime) {
            openingBalance += accountEffectOfTx(tx, accountId);
        }
    }

    let running = openingBalance;
    let inflows = 0;
    let outflows = 0;
    const transactions = [];
    for (const tx of all) {
        if (tx.time < startTime || tx.time > endTime) {
            continue;
        }
        const effect = accountEffectOfTx(tx, accountId);
        if (effect === 0) {
            continue;
        }
        const itemOpening = running;
        running += effect;
        if (effect > 0) {
            inflows += effect;
        } else {
            outflows += -effect;
        }
        transactions.push({
            ...tx,
            accountOpeningBalance: formatCents(itemOpening),
            accountClosingBalance: formatCents(running),
        });
    }

    return {
        transactions,
        totalInflows: formatCents(inflows),
        totalOutflows: formatCents(outflows),
        openingBalance: formatCents(openingBalance),
        closingBalance: formatCents(running),
    };
}

export function getNativeAmounts(startTime, endTime) {
    let income = 0;
    let expense = 0;
    for (const tx of getNativeTransactions()) {
        if (tx.time < startTime || tx.time > endTime) {
            continue;
        }
        if (tx.type === 2) {
            if (tx.categoryId === '201') {
                expense -= Math.abs(tx.sourceAmount);
            } else {
                income += Math.abs(tx.sourceAmount);
            }
        } else if (tx.type === 3) {
            expense += Math.abs(tx.sourceAmount);
        }
    }
    return {
        startTime,
        endTime,
        amounts: [{
            currency: 'CNY',
            // 原生金额接口以“分”的十进制字符串返回，由前端按显示精度格式化。
            incomeAmount: String(Math.max(income, 0)),
            expenseAmount: String(Math.max(expense, 0)),
        }],
    };
}

export function getWorkspaceSnapshot() {
    return buildSnapshot();
}

export function getTransactionEvidence(transactionId) {
    const snap = getWorkspaceSnapshot();
    const row = snap.view.rows.find((item) => String(ROW_NATIVE_ID[item.id] || '') === String(transactionId));
    if (!row || row.verify === 'manual' || row.eventId < 0) {
        return { evidence: [] };
    }
    const batch = snap.view.batches.find((item) => item.seq === row.batchSeq);
    const related = (eventIdsBy[row.eventId] || [])
        .map((id) => ROW_NATIVE_ID[id])
        .filter(Boolean)
        .map(String);
    return {
        evidence: [{
            transactionId: String(transactionId),
            eventId: eventIdOf(row.eventId),
            group: row.source.includes('补证') ? 'merge' : 'new',
            sourceKind: EVENT_SOURCES[row.eventId] || 'savings',
            channel: row.channel,
            verify: row.verify,
            accountId: accounts[row.accountIndex].id,
            accountName: row.accountName,
            batchId: batch ? `batch-${batch.seq}` : '',
            batchSeq: batch ? batch.seq : 0,
            fileNames: batch ? batch.fileNames : [],
            externalId: '',
            relatedExternalId: '',
            name: row.title,
            amount: row.amount,
            relatedTransactionIds: related,
        }],
    };
}
