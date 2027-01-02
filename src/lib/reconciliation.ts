// 多源对账（multi-source reconciliation）前端纯逻辑：不依赖网络、DOM 或 Pinia，
// 供 Vitest 直接断言，也是 S05 分层里"纯算法/业务逻辑"层的一部分。

import type {
    ReconciliationFileRange,
    ReconciliationCoverageCell,
    ReconciliationCoverageStatus,
    ReconciliationPreviewEvent,
    ReconciliationPreviewFile,
    ReconciliationSourceKind,
} from '@/models/reconciliation.ts';

// 覆盖状态 → 界面文案键（通过 useI18n 的 tt 翻译）
export const COVERAGE_STATUS_TEXT_KEY: Record<ReconciliationCoverageStatus, string> = {
    missing: 'Coverage Missing',
    partial: 'Coverage Partial',
    confirmed_zero: 'Coverage Confirmed Zero Flow',
    complete: 'Coverage Complete',
};

// 覆盖状态 → Vuetify 颜色名
export const COVERAGE_STATUS_COLOR: Record<ReconciliationCoverageStatus, string> = {
    missing: 'default',
    partial: 'warning',
    confirmed_zero: 'info',
    complete: 'success',
};

/**
 * 来源识别按文件名推断（真实四源解析属 Phase 1）。
 * 最终落点：信用卡 / 微信 / 支付宝，其余按储蓄卡处理。
 */
export function inferSourceKind(name: string): ReconciliationSourceKind {
    const n = name.toLowerCase();

    if (n.includes('信用卡') || n.includes('card') || n.includes('credit')) {
        return 'card';
    }
    if (n.includes('微信') || n.includes('wechat') || n.includes('wx')) {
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

/** 预览默认勾选"新增"与"合并补证"两组。 */
export function defaultSelectedEventIds(events: ReconciliationPreviewEvent[]): string[] {
    return events
        .filter((e) => e.group === 'new' || e.group === 'merge')
        .map((e) => e.eventId);
}

/** 解析失败的文件（status === 'error'），用于隔离与重传。 */
export function failedFiles(files: ReconciliationPreviewFile[]): ReconciliationPreviewFile[] {
    return files.filter((f) => f.status === 'error');
}

/** 覆盖矩阵各状态计数，用于"缺失 × · 部分 × · 完整 × · 明确零流水 ×"汇总行。 */
export function coverageStatusCounts(cells: ReconciliationCoverageCell[]): Record<ReconciliationCoverageStatus, number> {
    const counts: Record<ReconciliationCoverageStatus, number> = {
        missing: 0,
        partial: 0,
        confirmed_zero: 0,
        complete: 0,
    };

    for (const cell of cells) {
        counts[cell.status] += 1;
    }

    return counts;
}

/** 自然月格式化：年 + 两位月，例如 2026-12。 */
export function formatReconciliationPeriod(year: number, month: number): string {
    return `${year}-${String(month).padStart(2, '0')}`;
}

const ISO_DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

/** 判断是否为合法的 YYYY-MM-DD 日期（含闰年与月度天数校验）。 */
export function isValidISODate(value: string): boolean {
    if (!ISO_DATE_PATTERN.test(value)) {
        return false;
    }

    const [yearText, monthText, dayText] = value.split('-');
    const year = Number(yearText);
    const month = Number(monthText);
    const day = Number(dayText);
    const date = new Date(Date.UTC(year, month - 1, day));

    return date.getUTCFullYear() === year
        && date.getUTCMonth() === month - 1
        && date.getUTCDate() === day;
}

/** 从预览文件取可编辑的流水范围；优先使用结构化起止日期，旧响应退回解析自报范围。 */
export function flowRangeOf(file: Pick<ReconciliationPreviewFile, 'rangeStart' | 'rangeEnd' | 'declaredRange' | 'range'>): {
    start: string;
    end: string;
} {
    if (file.rangeStart && file.rangeEnd) {
        return { start: file.rangeStart, end: file.rangeEnd };
    }

    const matches = `${file.declaredRange || ''} ${file.range || ''}`.match(/\d{4}-\d{2}-\d{2}/g);
    if (matches && matches.length >= 2) {
        return { start: matches[0] ?? '', end: matches[1] ?? '' };
    }

    return { start: '', end: '' };
}

/** 流水范围须为合法日期，且开始日期不晚于结束日期。 */
export function isValidFlowRange(range: Pick<ReconciliationFileRange, 'start' | 'end'>): boolean {
    return isValidISODate(range.start)
        && isValidISODate(range.end)
        && range.start <= range.end;
}
