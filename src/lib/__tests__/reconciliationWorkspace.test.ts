import { describe, expect, it } from 'vitest';

import {
    buildNativeTransactionListRoute,
    daysInMonth,
    evidenceSourceLabelKey,
    formatDaySlash,
    formatGapText,
    formatMoney,
    formatSigned,
    nextMonthOf,
    nativeRouteForRemovedScreen,
    resolvePeriodPreset,
    shiftPeriod,
} from '@/lib/reconciliationWorkspace.ts';

describe('formatMoney and formatSigned', () => {
    it('should format cents with sign preserved', () => {
        expect(formatMoney(49000)).toBe('¥490.00');
        expect(formatMoney(-1600)).toBe('-¥16.00');
        expect(formatMoney(null)).toBe('—');
        expect(formatSigned(-1600)).toBe('-¥16.00');
        expect(formatSigned(2000)).toBe('+¥20.00');
        expect(formatSigned(0)).toBe('¥0.00');
    });
});

describe('formatGapText', () => {
    it('should describe gap ranges with day count', () => {
        expect(formatGapText(3, [[11, 20]])).toBe('03/11 至 03/20（10 天）');
        expect(formatGapText(3, [])).toBe('');
        expect(formatDaySlash(3, 5)).toBe('03/05');
    });
});

describe('period helpers', () => {
    it('should return the last day of each month', () => {
        expect(daysInMonth(2026, 3)).toBe(31);
        expect(daysInMonth(2026, 2)).toBe(28);
        expect(daysInMonth(2028, 2)).toBe(29);
        expect(daysInMonth(2026, 12)).toBe(31);
    });

    it('should roll over to the next year after December', () => {
        expect(nextMonthOf(2026, 12)).toEqual({ year: 2027, month: 1 });
        expect(nextMonthOf(2026, 3)).toEqual({ year: 2026, month: 4 });
    });

    it('should shift YYYY-MM periods by months across year boundaries', () => {
        expect(shiftPeriod('2026-10', 1)).toBe('2026-11');
        expect(shiftPeriod('2026-12', 1)).toBe('2027-01');
        expect(shiftPeriod('2026-01', -1)).toBe('2025-12');
        expect(shiftPeriod('2026-03', -14)).toBe('2025-01');
        expect(shiftPeriod('2026-03', 0)).toBe('2026-03');
        expect(shiftPeriod('', 1)).toBe('');
        expect(shiftPeriod('invalid', -1)).toBe('invalid');
    });

    it('should classify this month, last month and custom month presets', () => {
        expect(resolvePeriodPreset('2027-01', '2027-01')).toBe('this-month');
        expect(resolvePeriodPreset('2026-12', '2027-01')).toBe('last-month');
        expect(resolvePeriodPreset('2026-11', '2027-01')).toBe('custom');
        expect(resolvePeriodPreset('', '2027-01')).toBe('custom');
    });
});

describe('workspace navigation helpers', () => {
    it('should redirect removed workspace screens to native pages', () => {
        expect(nativeRouteForRemovedScreen('home')).toBe('/');
        expect(nativeRouteForRemovedScreen('transactions')).toBe('/transaction/list');
        expect(nativeRouteForRemovedScreen('accounts')).toBe('/account/list');
        expect(nativeRouteForRemovedScreen('stats')).toBe('/statistics/transaction');
        expect(nativeRouteForRemovedScreen('review')).toBeNull();
        expect(nativeRouteForRemovedScreen('import')).toBeNull();
    });

    it('should build a native transaction list route with account and CST month range', () => {
        expect(buildNativeTransactionListRoute('11', '2026-12')).toEqual({
            path: '/transaction/list',
            query: {
                dateType: '255',
                accountIds: '11',
                minTime: '1796054400',
                maxTime: '1798732799',
            },
        });
        expect(buildNativeTransactionListRoute('11', '')).toEqual({
            path: '/transaction/list',
            query: {
                dateType: '255',
                accountIds: '11',
            },
        });
    });

    it('should map evidence source kinds to translation keys', () => {
        expect(evidenceSourceLabelKey('savings')).toBe('Savings Card Statement');
        expect(evidenceSourceLabelKey('card')).toBe('Credit Card Statement');
        expect(evidenceSourceLabelKey('wechat')).toBe('WeChat Pay Statement');
        expect(evidenceSourceLabelKey('alipay')).toBe('Alipay Statement');
        expect(evidenceSourceLabelKey('unknown')).toBe('Reconciliation Import');
    });
});
