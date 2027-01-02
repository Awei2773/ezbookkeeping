// 多源对账工作台（演示 / 前端 mock 模式）视图模型。
// 金额均以分计；时间为 2026 年 3 月内的日号（date 为 1..31）。

export type WorkspaceScreen = 'home' | 'transactions' | 'import' | 'preview' | 'entry' | 'result' | 'review'
    | 'accounts' | 'statement' | 'coverage' | 'stats' | 'batches' | 'invest' | 'settings';

export type WorkspaceChannel = 'wechat' | 'alipay' | 'bank' | 'manual';
export type WorkspaceVerify = 'pending' | 'voucher' | 'manual';
export type WorkspaceAccountStatus = 'principal' | 'partial-coverage' | 'blocked' | 'need-voucher' | 'need-baseline'
    | 'matches-voucher' | 'differs';

export interface WorkspaceMetaAccount {
    index: number;
    id: string;
    name: string;
    short: string;
    kind: string;
    isLiability: boolean;
}

export interface WorkspaceFile {
    index: number;
    name: string;
    extension: string;
    startDay: number;
    endDay: number;
    accountIndex: number;
    rangeLabel: string;
}

export interface WorkspaceRow {
    id: string;
    date: number;
    title: string;
    accountIndex: number;
    accountName: string;
    amount: number;
    category: string;
    source: string;
    description: string;
    kind: string;
    channel: WorkspaceChannel;
    verify: WorkspaceVerify;
    sourceBatch: string;
    batchSeq: number | null;
    categoryEdited: boolean;
    editableCategory: boolean;
    eventId: number;
    runningBalance?: number | null;
}

export interface WorkspaceAccountView extends WorkspaceMetaAccount {
    net: number;
    current: number | null;
    end: number | null;
    anchor: number | null;
    base: number | null;
    statusKey: WorkspaceAccountStatus;
    gapCount: number;
}

export interface WorkspaceCoverageView {
    accountIndex: number;
    name: string;
    gaps: [number, number][];
    fileNames: string[];
}

export interface WorkspaceStatementView {
    accountIndex: number;
    gaps: [number, number][];
    cut: number;
    anchor: number | null;
    base: number | null;
    end: number | null;
    current: number | null;
    net: number;
    plus: number;
    minus: number;
    calc: number | null;
    delta: number | null;
    suggestion: number | null;
    actionKey: 'gap' | 'blocked' | 'need-voucher' | 'suggest' | 'delta' | 'match';
    isLiability: boolean;
    rows: WorkspaceRow[];
    afterRows: { date: number; title: string; amount: number }[];
    history: { accountIndex: number; value: number; old: number | null; reason: string; anchor: number | null }[];
}

export interface WorkspaceReviewTodo {
    index: number;
    eventId: string;
    name: string;
    description: string;
    reason: string;
    reasonKey: string;
    kind: 'question' | 'deferred' | 'reopened';
    source: string;
    sourceLabel: string;
    accountId: string;
    accountName: string;
    amount: number;
    bookDay: string;
    batchId: string;
    batchSeq: number;
    previewRev: number;
    eventIndex: number;
    isRefund: boolean;
    held: boolean;
    dependsOn: number;
    waitingOriginal: boolean;
    failed: boolean;
    canResume: boolean;
}

export interface WorkspaceReviewCandidate {
    id: string;
    eventId: string;
    transactionId?: string;
    kind: 'refundOriginal' | 'platformOrder';
    name: string;
    description?: string;
    bookDay: string;
    amount: number;
    componentAmount?: number;
    source: string;
    sourceLabel: string;
    accountId: string;
    accountName: string;
    posted: boolean;
    status?: string;
    matchTags?: string[];
}

export interface WorkspaceReviewAccountOption {
    accountId: string;
    name: string;
    kind: string;
    suggested: boolean;
}

export interface WorkspaceReviewComponent {
    accountId: string;
    categoryId?: string;
    sourceAmount: number;
    description?: string;
}

export type WorkspaceReviewResolutionKind = 'refund' | 'investment' | 'component' | 'platformEvidence' | 'generic';
export type WorkspaceReviewAction = 'merge' | 'independent' | 'transfer' | 'hold' | 'unhold';

export interface WorkspaceReviewDetail {
    event: WorkspaceReviewTodo;
    resolutionKind: WorkspaceReviewResolutionKind;
    actions: WorkspaceReviewAction[];
    batchSeq: number;
    previewRev: number;
    fileNames: string[];
    transactionType?: string;
    externalId?: string;
    currency?: string;
    status?: string;
    category?: string;
    candidates: WorkspaceReviewCandidate[];
    accountOptions: WorkspaceReviewAccountOption[];
    components: WorkspaceReviewComponent[];
}

export interface ReconciliationReviewDecideRequest {
    requestId: string;
    eventId: string;
    action: WorkspaceReviewAction;
    candidateId?: string;
    accountId?: string;
    components?: {
        accountId: string;
        sourceAmount: number;
    }[];
}

export interface WorkspaceReviewUncategorized {
    id: string;
    date: number;
    dateText: string;
    title: string;
    accountName: string;
    amount: number;
    category: string;
    source: string;
}

export interface WorkspaceReviewView {
    conflict: {
        pending: boolean;
        decision: string;
        eventId: string;
        handAmount: number;
        billAmount: number;
        diff: number;
    };
    todo: WorkspaceReviewTodo[];
    uncategorized: WorkspaceReviewUncategorized[];
}

export interface WorkspaceBatchEvent {
    index: number;
    name: string;
    protect?: string;
}

export interface WorkspaceBatchView {
    seq: number;
    ids: number[];
    fileNames: string[];
    newRows: number;
    mergeCount: number;
    counts: { done: number; fail: number; wait: number; removed: number };
    doneEvents: WorkspaceBatchEvent[];
    failEvents: WorkspaceBatchEvent[];
    waitEvents: WorkspaceBatchEvent[];
    removedEvents: WorkspaceBatchEvent[];
}

export interface WorkspaceAssetsView {
    cashAccounts: number[];
    cashTotal: number;
    debt: number | null;
    investment: number | null;
    net: number | null;
    complete: boolean;
}

export interface WorkspaceInvestExecution {
    actual: number;
    assigned0: number;
    paid: number;
    failure1: number;
    failure2: number;
    doneCount: number;
    autoSuccessRate: number;
    completionRate: number;
    alloc: number[];
}

export interface WorkspaceInvestView {
    products: string[];
    values: (number | null)[];
    versions: (number | null)[][];
    gainAvailable: boolean;
    gain: number | null;
    plans: { amount: number; frequency: string; effectiveDate: string }[];
    others: { product: string; frequency: string; amount: number }[];
    planNote: string;
    execution: WorkspaceInvestExecution;
}

export interface WorkspaceSettingsView {
    bindings: { label: string; value: string }[];
    thirdParty: { label: string; bound: boolean; value: string | null; broker: string };
    rules: { merchant: string; category: string }[];
    modelSuggestionOff: boolean;
}

export interface WorkspaceStatsView {
    dailyTotal: number;
    categories: { category: string; amount: number }[];
    investmentNet: number;
    assets: WorkspaceAssetsView;
}

export interface WorkspaceView {
    appliedFiles: number[];
    pending: boolean;
    rows: WorkspaceRow[];
    accounts: WorkspaceAccountView[];
    coverage: WorkspaceCoverageView[];
    statement: WorkspaceStatementView[];
    review: WorkspaceReviewView;
    batches: WorkspaceBatchView[];
    stats: WorkspaceStatsView;
    home: { assets: WorkspaceAssetsView; todoCount: number };
    invest: WorkspaceInvestView;
    settings: WorkspaceSettingsView;
}

export interface WorkspaceState {
    seq: number;
    anchor: (number | null)[];
    base: (number | null)[];
    decision: string;
    edits: Record<string, string>;
    plan: string;
    rules: Record<string, string>;
    hist: { accountIndex: number; value: number; old: number | null; reason: string; anchor: number | null }[];
    removed: number[];
    values: (number | null)[];
    versions: (number | null)[][];
    alloc: number[];
    plans: { amount: number; frequency: string; effectiveDate: string }[];
    others: { product: string; frequency: string; amount: number }[];
    bind: boolean;
    off: boolean;
    hide: boolean;
}

export interface WorkspaceMeta {
    month: number;
    year: number;
    period?: string;
    accounts: WorkspaceMetaAccount[];
    products: string[];
}

export interface WorkspaceSnapshot {
    meta: WorkspaceMeta;
    state?: WorkspaceState;
    view: WorkspaceView;
}

export interface WorkspacePreviewItem {
    index: number;
    name: string;
    description: string;
    selectable: boolean;
    editable: boolean;
}

export interface WorkspacePreviewGroup {
    key: 'new' | 'merge' | 'question' | 'ignore';
    items: WorkspacePreviewItem[];
}

export interface WorkspacePreview {
    work: number[];
    groups: WorkspacePreviewGroup[];
    counts: { total: number; newRows: number; merge: number; question: number; work: number };
    proposedRows: { id: string; date: number; title: string; accountName: string; amount: number; kind: string }[];
    impact: { accountIndex: number; accountName: string; net: number }[];
    bad: boolean;
    failureAllowed: boolean;
    canCommit: boolean;
}

export interface WorkspaceOpeningPreview {
    accountId: string;
    period: string;
    previewVersion: string;
    base: number | null;
    suggestion: number;
    calc: number | null;
    cut: number;
    gaps: [number, number][];
    anchor: number | null;
    end: number | null;
    current: number | null;
    affectedRows: number;
}

export interface WorkspaceUndoPreview {
    batchSeq: number;
    events: {
        index: number;
        eventId: string;
        name: string;
        protect?: string;
    }[];
    removable: string[];
    protectedCount: number;
}
