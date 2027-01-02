import { describe, expect, it } from 'vitest';

import {
    categoryEditTargetIds,
    computeGaps,
    daysInMonth,
    filterWorkspaceRows,
    formatDaySlash,
    formatGapText,
    formatMoney,
    formatSigned,
    nextMonthOf,
    prevMonthOf,
    resolvePeriodPreset,
    shiftPeriod,
} from '@/lib/reconciliationWorkspace.ts';
import type { WorkspaceRow } from '@/models/reconciliationWorkspace.ts';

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

describe('computeGaps', () => {
    const files = [
        { accountIndex: 0, startDay: 1, endDay: 10 },
        { accountIndex: 0, startDay: 21, endDay: 31 },
        { accountIndex: 0, startDay: 11, endDay: 20 },
        { accountIndex: 1, startDay: 1, endDay: 31 },
    ];

    it('should report middle gap when only first/last ten days imported', () => {
        expect(computeGaps(files, [0, 1, 3], 0)).toEqual([[11, 20]]);
    });

    it('should report leading gap when only late month imported', () => {
        expect(computeGaps(files, [1], 0)).toEqual([[1, 20]]);
    });

    it('should report full month gap when no file imported', () => {
        expect(computeGaps(files, [], 0)).toEqual([[1, 31]]);
    });

    it('should report no gap when all segments imported', () => {
        expect(computeGaps(files, [0, 1, 2], 0)).toEqual([]);
    });

    it('should only consider the requested account', () => {
        expect(computeGaps(files, [3], 0)).toEqual([[1, 31]]);
        expect(computeGaps(files, [0, 1, 2], 1)).toEqual([[1, 31]]);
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

    it('should roll over to the previous year before January', () => {
        expect(prevMonthOf(2026, 1)).toEqual({ year: 2025, month: 12 });
        expect(prevMonthOf(2026, 3)).toEqual({ year: 2026, month: 2 });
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

describe('categoryEditTargetIds', () => {
    it('should sync both combo components and the refund', () => {
        expect(categoryEditTargetIds('c')).toEqual(['c', 'w', 'r']);
        expect(categoryEditTargetIds('w')).toEqual(['c', 'w', 'r']);
    });

    it('should sync credit card expense and refund', () => {
        expect(categoryEditTargetIds('k')).toEqual(['k', 'u']);
    });

    it('should only change the row itself for other ids', () => {
        expect(categoryEditTargetIds('l')).toEqual(['l']);
        expect(categoryEditTargetIds('b')).toEqual(['b']);
    });
});

describe('filterWorkspaceRows', () => {
    const row = (id: string, accountIndex: number, channel: WorkspaceRow['channel'], verify: WorkspaceRow['verify'], source: string, category: string, sourceBatch = '手记'): WorkspaceRow => ({
        id, date: 1, title: id, accountIndex, accountName: 'acc' + accountIndex, amount: -1000,
        category, source, description: '', kind: '支出', channel, verify, sourceBatch,
        batchSeq: null, categoryEdited: false, editableCategory: false, eventId: -1,
    });

    const rows = [
        row('c', 0, 'wechat', 'voucher', '招行 + 微信', '日用'),
        row('w', 1, 'wechat', 'voucher', '微信 · 组合支付', '日用'),
        row('f', 0, 'bank', 'voucher', '招行 · 基金申购', '投资'),
        row('b', 2, 'manual', 'manual', '手工记录', '学习'),
    ];

    const base = { accountIndex: -1, channel: '', verify: '', source: '', category: '', batch: '', eventMode: false };

    it('should merge combo payment components into one event row in event mode', () => {
        const merged = filterWorkspaceRows(rows, { ...base, eventMode: true });
        const both = merged.find((r) => r.id === 'both');
        expect(both).toBeTruthy();
        expect(both?.amount).toBe(-7500);
        expect(merged.some((r) => r.id === 'w')).toBe(false);
    });

    it('should filter by channel, verify, source, category and batch', () => {
        expect(filterWorkspaceRows(rows, { ...base, channel: 'manual' }).map((r) => r.id)).toEqual(['b']);
        expect(filterWorkspaceRows(rows, { ...base, verify: 'manual' }).map((r) => r.id)).toEqual(['b']);
        expect(filterWorkspaceRows(rows, { ...base, source: '招行' }).map((r) => r.id)).toEqual(['c', 'f']);
        expect(filterWorkspaceRows(rows, { ...base, category: '投资' }).map((r) => r.id)).toEqual(['f']);
        expect(filterWorkspaceRows(rows, { ...base, batch: '手记' }).map((r) => r.id)).toEqual(['c', 'w', 'f', 'b']);
    });

    it('should treat account 3 as including the fund transfer row on account 0', () => {
        expect(filterWorkspaceRows(rows, { ...base, accountIndex: 3 }).map((r) => r.id)).toEqual(['f']);
        expect(filterWorkspaceRows(rows, { ...base, accountIndex: 1 }).map((r) => r.id)).toEqual(['w']);
    });
});
