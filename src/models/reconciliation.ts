// 多源对账（multi-source reconciliation）请求与响应模型。
// 金额以分计：预览/命令里的金额为 number；账户余额等展示值为 string（沿用 Bookkeeping 惯例，见 services 返回）。

export type ReconciliationSourceKind = 'savings' | 'card' | 'wechat' | 'alipay';

// 账户 × 月的覆盖状态：缺失（未提供任何来源）/ 部分（仅覆盖区间内一段）/
// 明确零流水（来源已覆盖且经核实无交易）/ 完整（覆盖整月）。
export type ReconciliationCoverageStatus = 'missing' | 'partial' | 'confirmed_zero' | 'complete';

export interface ReconciliationBatchCreateResponse {
    readonly batchId: string;
}

export interface ReconciliationFileKind {
    readonly kind: ReconciliationSourceKind;
}

export interface ReconciliationUploadRequest extends ReconciliationFileKind {
    readonly batchId: string;
    readonly fileId: string;
    readonly name?: string;
    readonly size?: number;
    readonly file?: File;
}

export interface ReconciliationUploadResponse {
    readonly batchId: string;
    readonly fileId: string;
}

export interface ReconciliationAnalyzeRequest {
    readonly batchId: string;
    readonly fileIds: string[];
    readonly accountIds: string[];
    readonly requireAccountConfirmation?: boolean;
}

export interface ReconciliationAnalyzeResponse {
    readonly batchId: string;
    readonly jobId: string;
    readonly batchRev: number;
}

export interface ReconciliationPreviewEvent {
    readonly eventId: string;
    readonly group: 'new' | 'merge' | 'question' | 'ignore';
    readonly time: number;
    readonly source: ReconciliationSourceKind;
    readonly description: string;
    readonly amount: number;
    readonly accountId: string;
    readonly categoryId?: string;
    readonly confidence?: number;
    readonly reason?: string;
    // 以下为展示所需的最小扩展字段（后端可返回，前端可忽略）。
    readonly name?: string;
    readonly category?: string;
    readonly selectable?: boolean;
    readonly editableCategory?: boolean;
    readonly newRowCount?: number;
    readonly components?: ReconciliationPreviewComponent[];
    readonly dependsOn?: string;
    readonly dependencyReady?: boolean;
    readonly note?: string;
    readonly index?: number;
}

export interface ReconciliationPreviewComponent {
    readonly accountId: string;
    readonly categoryId?: string;
    readonly sourceAmount: number;
    readonly description?: string;
}

export interface ReconciliationPreviewCounts {
    readonly total: number;
    readonly new: number;
    readonly merge: number;
    readonly question: number;
    readonly ignore: number;
}

export interface ReconciliationAccountCandidate {
    readonly accountId: string;
    readonly name?: string;
    readonly kind?: string;
}

export interface ReconciliationPreviewFile {
    readonly fileId: string;
    readonly name?: string;
    readonly kind: ReconciliationSourceKind;
    readonly declaredRange?: string; // 账单自报范围
    readonly range?: string;
    readonly rangeStart?: string;    // 解析得到的流水开始日期，如 "2026-12-01"
    readonly rangeEnd?: string;      // 解析得到的流水结束日期
    readonly template?: string;      // 已识别模板
    readonly pages?: number;         // 页数
    readonly count?: number;
    readonly total?: string;
    readonly status: 'ok' | 'error';
    readonly error?: string;         // 错误位置/原因
    readonly duplicate?: boolean;
    readonly note?: string;
    readonly accountId?: string;
    readonly accountConfirmed?: boolean;
    readonly accountCandidates?: ReconciliationAccountCandidate[];
}

export interface ReconciliationFileRange {
    readonly fileId: string;
    readonly start: string;
    readonly end: string;
}

export interface ReconciliationConfirmAccountFile {
    readonly fileId: string;
    readonly accountId: string;
    readonly start: string;
    readonly end: string;
}

export interface ReconciliationConfirmAccountsRequest {
    readonly batchId: string;
    readonly previewRev: number;
    readonly files: ReconciliationConfirmAccountFile[];
}

export interface ReconciliationCoverageCell {
    readonly accountId: string;
    readonly accountName?: string;
    readonly status: ReconciliationCoverageStatus;
    readonly note?: string;
}

export interface ReconciliationCoverageMatrix {
    readonly period: string;
    readonly cells: ReconciliationCoverageCell[];
    readonly crossMonthCandidates: string[]; // 候选的相邻自然月，如 ["2026-11", "2027-01"]
}

export interface ReconciliationPreviewResponse {
    readonly batchId: string;
    readonly previewRev: number;
    readonly sourceCount: number;
    readonly counts: ReconciliationPreviewCounts;
    readonly files: ReconciliationPreviewFile[];
    readonly events: ReconciliationPreviewEvent[];
    readonly coverage: ReconciliationCoverageMatrix;
    readonly nextCursor?: string;
    // 预览汇总扩展：默认选择的预计入账笔数与账户净额。
    readonly summary?: {
        readonly newRows: number;
        readonly accountImpacts: { readonly accountId: string; readonly accountName: string; readonly net: number }[];
        readonly bad: boolean;
    };
}

export interface ReconciliationCommitRequest {
    readonly requestId: string;
    readonly batchId: string;
    readonly previewRev: number;
    readonly eventIds: string[];
    readonly fileRanges?: ReconciliationFileRange[];
}

export interface ReconciliationCommandItem {
    readonly eventId: string;
    readonly state: 'queued' | 'running' | 'waiting' | 'failed' | 'stale' | 'stopped' | 'succeeded';
    readonly reused: boolean;
    readonly transactionIds: string[];
    readonly reason?: string;
}

export interface ReconciliationCommandCounts {
    readonly total: number;
    readonly queued: number;
    readonly running: number;
    readonly waiting: number;
    readonly failed: number;
    readonly stale: number;
    readonly stopped: number;
    readonly succeeded: number;
}

export interface ReconciliationCommand {
    readonly commandId: string;
    readonly requestId: string;
    readonly batchId: string;
    readonly state: 'queued' | 'running' | 'partial' | 'completed' | 'stopped';
    readonly counts: ReconciliationCommandCounts;
    readonly items: ReconciliationCommandItem[];
}

export interface ReconciliationProgressRequest {
    readonly requestId?: string;
    readonly commandId?: string;
}

export interface ReconciliationRetryRequest {
    readonly requestId: string;
    readonly commandId: string;
    readonly eventIds: string[];
}
