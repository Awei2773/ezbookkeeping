// 多源对账工作台前端纯逻辑：格式化、筛选与映射。
// 不依赖网络或 DOM，可直接被 Vitest 断言。

import type {
    WorkspaceAccountStatus,
    WorkspaceChannel,
    WorkspaceRow,
    WorkspaceVerify,
} from '@/models/reconciliationWorkspace.ts';

export const ACCOUNT_STATUS_TEXT_KEY: Record<WorkspaceAccountStatus, string> = {
    principal: 'Principal Basis',
    'partial-coverage': 'Coverage Incomplete',
    blocked: 'Has Pending Items',
    'need-voucher': 'Need Voucher',
    'need-baseline': 'Need Opening Confirmation',
    'matches-voucher': 'Matches Voucher',
    differs: 'Has Difference',
};

export const ACCOUNT_STATUS_COLOR: Record<WorkspaceAccountStatus, string> = {
    principal: 'default',
    'partial-coverage': 'warning',
    blocked: 'error',
    'need-voucher': 'info',
    'need-baseline': 'info',
    'matches-voucher': 'success',
    differs: 'error',
};

export const CHANNEL_TEXT_KEY: Record<WorkspaceChannel, string> = {
    wechat: 'WeChat Pay',
    alipay: 'Alipay',
    bank: 'Bank Direct',
    manual: 'Manual Entry',
};

export const VERIFY_TEXT_KEY: Record<WorkspaceVerify, string> = {
    pending: 'Amount Pending Review',
    voucher: 'Voucher Linked',
    manual: 'Manual Only',
};

export const STATEMENT_ACTION_TEXT_KEY: Record<string, string> = {
    gap: 'Gap Blocks Opening',
    blocked: 'Amount Conflict Blocks Opening',
    'need-voucher': 'Need Closing Voucher',
    suggest: 'Opening Can Be Derived',
    delta: 'Voucher Differs From Ledger',
    match: 'Ledger Matches Voucher',
};

export function formatMoney(cents: number | null | undefined): string {
    if (cents == null) {
        return '—';
    }

    return (cents < 0 ? '-¥' : '¥') + (Math.abs(cents) / 100).toFixed(2);
}

export function formatSigned(cents: number | null | undefined): string {
    if (cents == null) {
        return '—';
    }

    return (cents > 0 ? '+' : '') + formatMoney(cents);
}

export function formatDay(date: number): string {
    return String(date).padStart(2, '0') + '日';
}

export function formatDaySlash(month: number, date: number): string {
    return String(month).padStart(2, '0') + '/' + String(date).padStart(2, '0');
}

export function daysInMonth(year: number, month: number): number {
    return new Date(year, month, 0).getDate();
}

export function nextMonthOf(year: number, month: number): { year: number; month: number } {
    return month === 12 ? { year: year + 1, month: 1 } : { year, month: month + 1 };
}

export function prevMonthOf(year: number, month: number): { year: number; month: number } {
    return month === 1 ? { year: year - 1, month: 12 } : { year, month: month - 1 };
}

/** 对 YYYY-MM 期间前后平移 delta 个月，返回新的 YYYY-MM 字符串。 */
export function shiftPeriod(period: string, delta: number): string {
    const match = /^(\d{4})-(\d{2})$/.exec(period || '');
    if (!match) {
        return period || '';
    }
    let year = Number(match[1]);
    let month = Number(match[2]) + delta;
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

export type PeriodPreset = 'this-month' | 'last-month' | 'custom';

export function resolvePeriodPreset(period: string, naturalCurrentPeriod: string): PeriodPreset {
    if (!period || !naturalCurrentPeriod) {
        return 'custom';
    }
    if (period === naturalCurrentPeriod) {
        return 'this-month';
    }
    if (period === shiftPeriod(naturalCurrentPeriod, -1)) {
        return 'last-month';
    }
    return 'custom';
}

export function formatGapText(month: number, gaps: [number, number][]): string {
    return gaps
        .map(([a, b]) => `${formatDaySlash(month, a)} 至 ${formatDaySlash(month, b)}（${b - a + 1} 天）`)
        .join('、');
}

export function formatFileRange(month: number, startDay: number, endDay: number): string {
    return `${formatDaySlash(month, startDay)} – ${formatDaySlash(month, endDay)}`;
}

/** 事务详情里修改分类所影响的关联记录：组合支付需同步两侧与退款，信用卡需同步退款。 */
export function categoryEditTargetIds(rowId: string): string[] {
    if (rowId === 'c' || rowId === 'w') {
        return ['c', 'w', 'r'];
    }
    if (rowId === 'k') {
        return ['k', 'u'];
    }
    return [rowId];
}

export function forAccountRow(row: WorkspaceRow, accountIndex: number): boolean {
    return row.accountIndex === accountIndex || (accountIndex === 3 && row.id === 'f');
}

export interface WorkspaceRowFilters {
    accountIndex: number;
    channel: string;
    verify: string;
    source: string;
    category: string;
    batch: string;
    eventMode: boolean;
}

/**
 * 交易列表筛选与业务事件合并：
 * 渠道 / 核对状态 / 来源 / 分类 / 批次，eventMode 下把组合支付两侧合并为一行。
 */
export function filterWorkspaceRows(rows: WorkspaceRow[], filters: WorkspaceRowFilters): WorkspaceRow[] {
    let result = rows;

    if (filters.accountIndex >= 0) {
        result = result.filter((r) => forAccountRow(r, filters.accountIndex));
    }

    result = result.filter((r) => {
        if (filters.channel && filters.channel !== r.channel) {
            return false;
        }
        if (filters.verify && filters.verify !== r.verify) {
            return false;
        }
        if (filters.source && !r.source.includes(filters.source)) {
            return false;
        }
        if (filters.category && filters.category !== r.category) {
            return false;
        }
        if (filters.batch && filters.batch !== r.sourceBatch) {
            return false;
        }
        return true;
    });

    if (filters.eventMode && ['c', 'w'].every((id) => result.some((r) => r.id === id))) {
        result = result
            .filter((r) => r.id !== 'w')
            .map((r) => (r.id === 'c' ? { ...r, id: 'both', title: '组合支付 · 一次消费', amount: -7500, source: '两笔出资', kind: '支出' } : r));
    }

    return result;
}

export function sumAmount(rows: WorkspaceRow[]): number {
    return rows.reduce((total, r) => total + r.amount, 0);
}

/** 按账单声明日期逐日核对缺口：返回未覆盖的 [start, end] 日期段。 */
export function computeGaps(
    files: { accountIndex: number; startDay: number; endDay: number }[],
    appliedIndices: number[],
    accountIndex: number,
    daysInMonth = 31
): [number, number][] {
    const gaps: [number, number][] = [];
    let start = 0;

    for (let day = 1; day <= daysInMonth + 1; day++) {
        const missing = day <= daysInMonth && !appliedIndices.some((i) => {
            const file = files[i];
            return !!file && file.accountIndex === accountIndex && file.startDay <= day && file.endDay >= day;
        });

        if (missing && !start) {
            start = day;
        }
        if (!missing && start) {
            gaps.push([start, day - 1]);
            start = 0;
        }
    }

    return gaps;
}
