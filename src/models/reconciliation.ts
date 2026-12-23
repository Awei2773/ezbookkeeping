// 多源对账（multi-source reconciliation）请求与响应模型。
// 金额以分计：预览/命令里的金额为 number；账户余额等展示值为 string（沿用 Bookkeeping 惯例，见 services 返回）。

export interface ReconciliationBatchCreateResponse {
    readonly batchId: string;
}

export interface ReconciliationFileKind {
    readonly kind: 'savings' | 'card' | 'wechat' | 'alipay';
}

export interface ReconciliationUploadRequest extends ReconciliationFileKind {
    readonly batchId: string;
    readonly fileId: string;
    readonly name?: string;
    readonly size?: number;
}

export interface ReconciliationUploadResponse {
    readonly batchId: string;
    readonly fileId: string;
}

export interface ReconciliationAnalyzeRequest {
    readonly batchId: string;
    readonly fileIds: string[];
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
    readonly source: 'savings' | 'card' | 'wechat' | 'alipay';
    readonly description: string;
    readonly amount: number;
    readonly accountId: string;
    readonly categoryId?: string;
    readonly confidence?: number;
    readonly reason?: string;
}

export interface ReconciliationPreviewCounts {
    readonly total: number;
    readonly new: number;
    readonly merge: number;
    readonly question: number;
    readonly ignore: number;
}

export interface ReconciliationPreviewFile {
    readonly fileId: string;
    readonly name?: string;
    readonly kind: 'savings' | 'card' | 'wechat' | 'alipay';
    readonly range?: string;
    readonly count?: number;
    readonly total?: string;
    readonly status: 'ok' | 'error';
    readonly error?: string;
}

export interface ReconciliationPreviewResponse {
    readonly batchId: string;
    readonly previewRev: number;
    readonly sourceCount: number;
    readonly counts: ReconciliationPreviewCounts;
    readonly files: ReconciliationPreviewFile[];
    readonly events: ReconciliationPreviewEvent[];
    readonly nextCursor?: string;
}

export interface ReconciliationCommitRequest {
    readonly requestId: string;
    readonly batchId: string;
    readonly previewRev: number;
    readonly eventIds: string[];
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