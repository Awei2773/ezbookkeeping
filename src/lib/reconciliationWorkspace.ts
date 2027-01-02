// 多源对账工作台前端纯逻辑：格式化、期间与跳转映射。
// 不依赖网络或 DOM，可直接被 Vitest 断言。

import type {
    WorkspaceAccountStatus,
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

const EVIDENCE_SOURCE_LABEL_KEYS: Record<string, string> = {
    savings: 'Savings Card Statement',
    card: 'Credit Card Statement',
    wechat: 'WeChat Pay Statement',
    alipay: 'Alipay Statement',
};

export function evidenceSourceLabelKey(kind: string): string {
    return EVIDENCE_SOURCE_LABEL_KEYS[kind] ?? 'Reconciliation Import';
}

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

/** Removed workspace screens should land on the corresponding native page. */
export function nativeRouteForRemovedScreen(screen: string): string | null {
    switch (screen) {
        case 'home':
            return '/';
        case 'transactions':
            return '/transaction/list';
        case 'accounts':
            return '/account/list';
        case 'stats':
            return '/statistics/transaction';
        default:
            return null;
    }
}

/**
 * Build the native transaction list route for one account and a CST calendar
 * month. Empty or invalid periods only filter by account.
 */
export function buildNativeTransactionListRoute(accountId: string, period: string): { path: string; query: Record<string, string> } {
    const query: Record<string, string> = {
        dateType: '255',
        accountIds: accountId,
    };
    const match = /^(\d{4})-(\d{2})$/.exec(period || '');
    if (match) {
        const year = Number(match[1]);
        const month = Number(match[2]);
        if (month >= 1 && month <= 12) {
            const cstOffsetSeconds = 8 * 3600;
            query['minTime'] = String(Math.floor(Date.UTC(year, month - 1, 1, 0, 0, 0) / 1000) - cstOffsetSeconds);
            query['maxTime'] = String(Math.floor(Date.UTC(year, month, 1, 0, 0, 0) / 1000) - cstOffsetSeconds - 1);
        }
    }
    return {
        path: '/transaction/list',
        query,
    };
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
