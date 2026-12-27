import { describe, expect, it } from 'vitest';

import {
    COVERAGE_STATUS_COLOR,
    COVERAGE_STATUS_TEXT_KEY,
    coverageStatusCounts,
    defaultSelectedEventIds,
    failedFiles,
    flowRangeOf,
    formatReconciliationPeriod,
    inferSourceKind,
    isValidFlowRange,
    isValidISODate,
} from '@/lib/reconciliation.ts';

import type {
    ReconciliationCoverageCell,
    ReconciliationPreviewEvent,
    ReconciliationPreviewFile,
} from '@/models/reconciliation.ts';

describe('inferSourceKind', () => {
    it('should infer card from Chinese or English name', () => {
        expect(inferSourceKind('招行信用卡_2026-12.csv')).toBe('card');
        expect(inferSourceKind('credit-card-2026.pdf')).toBe('card');
    });

    it('should infer wechat and alipay', () => {
        expect(inferSourceKind('微信支付账单_2026-12.xlsx')).toBe('wechat');
        expect(inferSourceKind('wx_bill.xlsx')).toBe('wechat');
        expect(inferSourceKind('支付宝_2026-12.csv')).toBe('alipay');
        expect(inferSourceKind('alipay.csv')).toBe('alipay');
    });

    it('should fall back to savings for unrecognized names', () => {
        expect(inferSourceKind('招行储蓄卡_2026-12.csv')).toBe('savings');
        expect(inferSourceKind('unknown.pdf')).toBe('savings');
    });

    it('should use extension hints only when the name has no source keyword', () => {
        expect(inferSourceKind('any-file.xlsx')).toBe('wechat');
        expect(inferSourceKind('any-file.csv')).toBe('alipay');
        expect(inferSourceKind('any-file.pdf')).toBe('savings');
    });
});

describe('defaultSelectedEventIds', () => {
    const event = (eventId: string, group: ReconciliationPreviewEvent['group']): ReconciliationPreviewEvent => ({
        eventId, group, time: 0, source: 'savings', description: eventId, amount: 0, accountId: '11',
    });

    it('should select only new and merge events by default', () => {
        const events = [
            event('a', 'new'),
            event('b', 'merge'),
            event('c', 'question'),
            event('d', 'ignore'),
        ];
        expect(defaultSelectedEventIds(events)).toEqual(['a', 'b']);
    });

    it('should return empty array for empty input', () => {
        expect(defaultSelectedEventIds([])).toEqual([]);
    });
});

describe('failedFiles', () => {
    const file = (fileId: string, status: 'ok' | 'error'): ReconciliationPreviewFile => ({
        fileId, kind: 'savings', status,
    });

    it('should isolate files with error status', () => {
        const files = [file('f1', 'ok'), file('f2', 'error'), file('f3', 'ok')];
        expect(failedFiles(files).map((f) => f.fileId)).toEqual(['f2']);
    });

    it('should return empty array when no file failed', () => {
        expect(failedFiles([file('f1', 'ok')])).toEqual([]);
    });
});

describe('coverageStatusCounts', () => {
    it('should count every coverage status', () => {
        const cells: ReconciliationCoverageCell[] = [
            { accountId: '11', status: 'complete' },
            { accountId: '12', status: 'partial' },
            { accountId: '13', status: 'confirmed_zero' },
            { accountId: '14', status: 'missing' },
            { accountId: '15', status: 'partial' },
        ];
        expect(coverageStatusCounts(cells)).toEqual({
            complete: 1, partial: 2, confirmed_zero: 1, missing: 1,
        });
    });

    it('should return zeros for empty cells', () => {
        expect(coverageStatusCounts([])).toEqual({
            complete: 0, partial: 0, confirmed_zero: 0, missing: 0,
        });
    });
});

describe('formatReconciliationPeriod', () => {
    it('should zero-pad month', () => {
        expect(formatReconciliationPeriod(2026, 12)).toBe('2026-12');
        expect(formatReconciliationPeriod(2026, 3)).toBe('2026-03');
    });
});

describe('coverage status metadata', () => {
    it('should have labels and colors for every status', () => {
        const statuses = ['missing', 'partial', 'confirmed_zero', 'complete'] as const;
        for (const status of statuses) {
            expect(COVERAGE_STATUS_TEXT_KEY[status]).toBeTruthy();
            expect(COVERAGE_STATUS_COLOR[status]).toBeTruthy();
        }
    });
});

describe('flowRangeOf', () => {
    it('should prefer structured range dates', () => {
        expect(flowRangeOf({
            rangeStart: '2024-01-01',
            rangeEnd: '2024-12-31',
            declaredRange: '2025-01-01 ~ 2025-12-31',
        })).toEqual({ start: '2024-01-01', end: '2024-12-31' });
    });

    it('should fall back to parsed declared or display ranges', () => {
        expect(flowRangeOf({ declaredRange: '2026-12-01 ~ 2026-12-10' }))
            .toEqual({ start: '2026-12-01', end: '2026-12-10' });
        expect(flowRangeOf({ range: '2026-12-11 ~ 2026-12-20' }))
            .toEqual({ start: '2026-12-11', end: '2026-12-20' });
    });

    it('should return empty range when no dates are present', () => {
        expect(flowRangeOf({})).toEqual({ start: '', end: '' });
    });
});

describe('flow range validation', () => {
    it('should validate real calendar dates', () => {
        expect(isValidISODate('2024-02-29')).toBe(true);
        expect(isValidISODate('2026-02-29')).toBe(false);
        expect(isValidISODate('2026-13-01')).toBe(false);
        expect(isValidISODate('2026-12-1')).toBe(false);
    });

    it('should require valid dates and ordered range', () => {
        expect(isValidFlowRange({ start: '2024-01-01', end: '2024-12-31' })).toBe(true);
        expect(isValidFlowRange({ start: '2024-12-31', end: '2024-01-01' })).toBe(false);
        expect(isValidFlowRange({ start: '2024-02-30', end: '2024-03-01' })).toBe(false);
        expect(isValidFlowRange({ start: '', end: '2024-03-01' })).toBe(false);
    });
});
