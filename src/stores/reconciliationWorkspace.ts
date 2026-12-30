import { ref, computed } from 'vue';
import { defineStore } from 'pinia';

import services from '@/lib/services.ts';
import { flowRangeOf, inferSourceKind, isValidFlowRange } from '@/lib/reconciliation.ts';
import { nextMonthOf, shiftPeriod } from '@/lib/reconciliationWorkspace.ts';
import { isMockModeEnabled } from '@/lib/server_settings.ts';

import type {
    WorkspaceOpeningPreview,
    WorkspaceScreen,
    WorkspaceSnapshot,
    WorkspaceUndoPreview,
} from '@/models/reconciliationWorkspace.ts';
import type {
    ReconciliationCommand,
    ReconciliationPreviewEvent,
    ReconciliationPreviewResponse,
    ReconciliationSourceKind,
} from '@/models/reconciliation.ts';

export interface WorkspaceActionResult {
    ok: boolean;
    error?: string;
}

export interface ImportFileEntry {
    fileId: string;
    file: File;
    name: string;
    size: number;
    kind: ReconciliationSourceKind;
    state: 'pending' | 'uploading' | 'uploaded' | 'error';
    error?: string;
}

function errorText(error: unknown): string {
    const candidate = error as {
        message?: string;
        response?: { data?: { errorMessage?: string } };
    } | null;
    return candidate?.response?.data?.errorMessage || candidate?.message || '操作失败';
}

function requestId(): string {
    return `recon-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function responseError(reply: { data?: unknown } | null | undefined): string | undefined {
    const data = reply?.data as { errorMessage?: string } | undefined;
    return data?.errorMessage;
}

export function defaultImportEventIds(events: ReconciliationPreviewEvent[]): string[] {
    return events
        .filter((e) => e.selectable !== false && (e.group === 'new' || e.group === 'merge'))
        .map((e) => e.eventId);
}

/**
 * 多源对账工作台 store。
 * 导入流程走批次契约（创建批次 → 上传任意文件 → 分析 → 预览 → 提交），
 * 工作台各页面读取正式只读模型，操作走领域接口。
 */
export const useReconciliationWorkspaceStore = defineStore('reconciliationWorkspace', () => {
    const snapshot = ref<WorkspaceSnapshot | null>(null);
    const loading = ref<boolean>(false);
    const errorMessage = ref<string>('');

    // 导航与筛选（纯前端状态）
    const screen = ref<WorkspaceScreen>('home');
    const month = ref<number>(3);
    // 工作台当前浏览期间（YYYY-MM）；空字符串表示使用服务端默认（当前自然月）。
    const period = ref<string>('');
    // 统计页时间区间（YYYY-MM）；非空 start+end 时按区间汇总，否则按浏览期间。
    const statsRangeMode = ref<boolean>(false);
    const statsStartPeriod = ref<string>('');
    const statsEndPeriod = ref<string>('');
    const filterAccount = ref<number>(-1);
    const channelFilter = ref<string>('');
    const verifyFilter = ref<string>('');
    const sourceFilter = ref<string>('');
    const categoryFilter = ref<string>('');
    const batchFilter = ref<string>('');
    const eventMode = ref<boolean>(false);
    const accountIndex = ref<number>(0);
    const reviewTab = ref<number>(0);
    const statsTab = ref<number>(0);
    const investTab = ref<number>(0);
    const savedFilter = ref<unknown[] | null>(null);

    // 导入流程状态
    const importFiles = ref<ImportFileEntry[]>([]);
    const importBatchId = ref<string>('');
    const importPreviewRev = ref<number>(0);
    const importPreview = ref<ReconciliationPreviewResponse | null>(null);
    const importSelectedEventIds = ref<string[]>([]);
    const importLoading = ref<boolean>(false);
    const importError = ref<string>('');
    const importCommand = ref<ReconciliationCommand | null>(null);
    const importAccountIds = ref<string[]>([]);
    const importFileRanges = ref<Record<string, { start: string; end: string }>>({});
    const page = ref<number>(0);
    const pageSize = ref<number>(50);
    let importFileSeq = 0;

    const meta = computed(() => snapshot.value?.meta ?? null);
    const view = computed(() => snapshot.value?.view ?? null);
    const state = computed(() => snapshot.value?.state ?? null);
    const currentAccount = computed(() => snapshot.value?.view.accounts[accountIndex.value] ?? null);
    const currentStatement = computed(() => snapshot.value?.view.statement[accountIndex.value] ?? null);

    function go(next: WorkspaceScreen): void {
        screen.value = next;
    }

    function setPeriod(next: string): Promise<void> {
        period.value = next || '';
        return load();
    }

    function shiftCurrentPeriod(delta: number): Promise<void> {
        const base = period.value || meta.value?.period || '';
        return setPeriod(shiftPeriod(base, delta));
    }

    function resetPeriod(): Promise<void> {
        period.value = '';
        return load();
    }

    function setStatsRange(startPeriod: string, endPeriod: string): Promise<void> {
        statsRangeMode.value = !!(startPeriod || endPeriod);
        statsStartPeriod.value = startPeriod || '';
        statsEndPeriod.value = endPeriod || '';
        return load();
    }

    function handleError(error: unknown): void {
        errorMessage.value = errorText(error);
    }

    function currentPeriod(): string {
        return meta.value?.period || `${meta.value?.year || new Date().getFullYear()}-${String(meta.value?.month || 1).padStart(2, '0')}`;
    }

    function accountIdByIndex(index: number): string | undefined {
        return meta.value?.accounts.find((a) => a.index === index)?.id;
    }

    function load(): Promise<void> {
        loading.value = true;
        errorMessage.value = '';

        const current = period.value || '';

        return Promise.all([
            services.getReconciliationMeta(current),
            services.getReconciliationOverview(current),
            services.getReconciliationRows(current),
            services.getReconciliationCoverage(current),
            services.getReconciliationReview(current),
            services.getReconciliationAccounts(current),
            services.getReconciliationStatementList(current),
            statsRangeMode.value
                ? services.getReconciliationStats({ startPeriod: statsStartPeriod.value, endPeriod: statsEndPeriod.value })
                : services.getReconciliationStats({ period: current }),
            services.getReconciliationBatches(),
            services.getReconciliationInvest(),
            services.getReconciliationSettings(),
        ]).then(([
            metaReply,
            overviewReply,
            rowsReply,
            coverageReply,
            reviewReply,
            accountsReply,
            statementsReply,
            statsReply,
            batchesReply,
            investReply,
            settingsReply,
        ]) => {
            const replies = [metaReply, overviewReply, rowsReply, coverageReply, reviewReply, accountsReply,
                statementsReply, statsReply, batchesReply, investReply, settingsReply];
            const failed = replies.find((reply) => !reply.data || !reply.data.success || !reply.data.result);

            if (failed || !metaReply.data.result || !overviewReply.data.result || !rowsReply.data.result
                || !coverageReply.data.result || !reviewReply.data.result || !accountsReply.data.result
                || !statementsReply.data.result || !statsReply.data.result || !batchesReply.data.result
                || !investReply.data.result || !settingsReply.data.result) {
                throw { message: responseError(failed) || 'Unable to load reconciliation workspace' };
            }

            const meta = metaReply.data.result;
            const overview = overviewReply.data.result;

            snapshot.value = {
                meta,
                view: {
                    appliedFiles: [],
                    pending: overview.pending,
                    rows: rowsReply.data.result.rows,
                    accounts: accountsReply.data.result.accounts,
                    coverage: coverageReply.data.result.coverage,
                    statement: statementsReply.data.result.statement,
                    review: reviewReply.data.result.review,
                    batches: batchesReply.data.result.batches,
                    stats: statsReply.data.result.stats,
                    home: overview.home,
                    invest: investReply.data.result.invest,
                    settings: settingsReply.data.result.settings,
                },
            };
            loading.value = false;

            const nextMonth = nextMonthOf(meta.year, meta.month).month;
            if (month.value !== meta.month && month.value !== nextMonth) {
                month.value = meta.month;
            }
            if (importAccountIds.value.length === 0) {
                importAccountIds.value = meta.accounts.map((a) => a.id);
            }
        }).catch((error) => {
            loading.value = false;
            handleError(error);
        });
    }

    function runService(call: () => Promise<{ data?: { success?: boolean } }>): Promise<WorkspaceActionResult> {
        return call().then(async (reply) => {
            if (!reply.data || !reply.data.success) {
                return { ok: false, error: responseError(reply) || '操作失败' };
            }
            await load();
            return { ok: true };
        }).catch((error) => ({ ok: false, error: errorText(error) }));
    }

    // ---- 导入流程（批次契约） ----
    function resetImportFileRanges(): void {
        importFileRanges.value = {};
    }

    function setImportFileRangesFromPreview(files: { fileId: string, rangeStart?: string, rangeEnd?: string, declaredRange?: string, range?: string }[]): void {
        const next: Record<string, { start: string; end: string }> = {};
        for (const file of files) {
            next[file.fileId] = flowRangeOf(file);
        }
        importFileRanges.value = next;
    }

    function getImportFileRange(fileId: string): { start: string; end: string } {
        return importFileRanges.value[fileId] ?? { start: '', end: '' };
    }

    function setImportFileRange(fileId: string, field: 'start' | 'end', value: string): void {
        const current = getImportFileRange(fileId);
        importFileRanges.value = {
            ...importFileRanges.value,
            [fileId]: {
                ...current,
                [field]: value,
            },
        };
        if (importError.value) {
            importError.value = '';
        }
    }

    function addImportFiles(files: File[]): void {
        for (const file of files) {
            importFiles.value.push({
                fileId: `import-${++importFileSeq}-${Date.now()}`,
                file,
                name: file.name,
                size: file.size,
                kind: inferSourceKind(file.name),
                state: 'pending',
            });
        }
        importPreview.value = null;
        importSelectedEventIds.value = [];
        importPreviewRev.value = 0;
        importBatchId.value = '';
        resetImportFileRanges();
    }

    function removeImportFile(fileId: string): void {
        importFiles.value = importFiles.value.filter((f) => f.fileId !== fileId);
        importPreview.value = null;
        importSelectedEventIds.value = [];
        importPreviewRev.value = 0;
        importBatchId.value = '';
        resetImportFileRanges();
    }

    function setImportFileKind(fileId: string, kind: ReconciliationSourceKind): void {
        const entry = importFiles.value.find((f) => f.fileId === fileId);
        if (entry) {
            entry.kind = kind;
        }
    }

    function reuploadImportFile(fileId: string, file: File): void {
        const entry = importFiles.value.find((f) => f.fileId === fileId);
        if (!entry) {
            addImportFiles([file]);
            return;
        }
        entry.file = file;
        entry.name = file.name;
        entry.size = file.size;
        entry.kind = inferSourceKind(file.name);
        entry.state = 'pending';
        entry.error = undefined;
        importPreview.value = null;
        importSelectedEventIds.value = [];
        importPreviewRev.value = 0;
        importBatchId.value = '';
        resetImportFileRanges();
    }

    function analyzeImport(): Promise<WorkspaceActionResult> {
        if (importFiles.value.length === 0) {
            return Promise.resolve({ ok: false, error: '请选择来源文件' });
        }
        importLoading.value = true;
        importError.value = '';
        importPreview.value = null;
        importSelectedEventIds.value = [];
        resetImportFileRanges();
        page.value = 0;

        const accountIds = importAccountIds.value.slice();

        return services.createReconciliationBatch().then((reply) => {
            const batchId = reply.data?.result?.batchId;
            if (!reply.data?.success || !batchId) {
                throw { message: 'Unable to create reconciliation batch' };
            }
            importBatchId.value = batchId;
            importPreviewRev.value = 0;

            return Promise.all(importFiles.value.map((entry) => {
                entry.state = 'uploading';
                entry.error = undefined;
                // mock 后端不解析文件内容；传一个同名占位文件即可，避免把手机上选中的大图/大文件整份传回宿主。
                // 真实模式（服务端没有 m:1）仍上传原始文件。
                const uploadFile = isMockModeEnabled()
                    ? new File([new Uint8Array([0])], entry.name, { type: entry.file.type || 'application/octet-stream' })
                    : entry.file;
                return services.uploadReconciliationFile({
                    batchId,
                    fileId: entry.fileId,
                    kind: entry.kind,
                    name: entry.name,
                    size: entry.size,
                    file: uploadFile,
                }).then((uploaded) => {
                    if (!uploaded.data?.success) {
                        entry.state = 'error';
                        entry.error = responseError(uploaded) || '上传失败';
                    } else {
                        entry.state = 'uploaded';
                    }
                }).catch((error) => {
                    entry.state = 'error';
                    entry.error = errorText(error);
                });
            })).then(() => {
                const fileIds = importFiles.value.filter((e) => e.state === 'uploaded').map((e) => e.fileId);
                if (fileIds.length === 0) {
                    throw { message: '没有上传成功的文件' };
                }
                return services.analyzeReconciliationBatch({ batchId, fileIds, accountIds });
            }).then((analyzed) => {
                const rev = analyzed.data?.result?.batchRev;
                if (!analyzed.data?.success || !rev) {
                    throw { message: responseError(analyzed) || '分析失败' };
                }
                importPreviewRev.value = rev;
                return services.getReconciliationPreview(batchId, rev);
            }).then((previewReply) => {
                const previewResult = previewReply.data?.result;
                if (!previewReply.data?.success || !previewResult) {
                    throw { message: responseError(previewReply) || '无法读取预览' };
                }
                importPreview.value = previewResult;
                importPreviewRev.value = previewResult.previewRev;
                importSelectedEventIds.value = defaultImportEventIds(previewResult.events);
                setImportFileRangesFromPreview(previewResult.files);
                importLoading.value = false;
                go('preview');
                return { ok: true };
            });
        }).catch((error) => {
            importLoading.value = false;
            importError.value = errorText(error);
            return { ok: false, error: importError.value };
        });
    }

    function toggleImportEvent(eventId: string): void {
        const i = importSelectedEventIds.value.indexOf(eventId);
        if (i >= 0) {
            importSelectedEventIds.value.splice(i, 1);
        } else {
            importSelectedEventIds.value.push(eventId);
        }
    }

    function selectAllImportEvents(): void {
        importSelectedEventIds.value = defaultImportEventIds(importPreview.value?.events ?? []);
    }

    function clearImportSelection(): void {
        importSelectedEventIds.value = [];
    }

    function waitForCommand(command: ReconciliationCommand): Promise<ReconciliationCommand> {
        if (command.state !== 'queued' && command.state !== 'running') {
            return Promise.resolve(command);
        }
        return new Promise((resolve, reject) => {
            services.getReconciliationProgress({ requestId: command.requestId }).then((reply) => {
                const next = reply.data?.result;
                if (!reply.data?.success || !next) {
                    reject({ message: 'Unable to query reconciliation progress' });
                    return;
                }
                waitForCommand(next).then(resolve).catch(reject);
            }).catch(reject);
        });
    }

    function commitImport(): Promise<WorkspaceActionResult> {
        if (!importPreview.value || importSelectedEventIds.value.length === 0) {
            return Promise.resolve({ ok: false, error: '请选择要入账的事件' });
        }

        const fileRanges = importPreview.value.files
            .filter((file) => file.status === 'ok')
            .map((file) => {
                const range = getImportFileRange(file.fileId);
                return { fileId: file.fileId, start: range.start, end: range.end };
            });
        const invalidRange = fileRanges.find((range) => !isValidFlowRange(range));
        if (invalidRange) {
            importError.value = '流水开始和结束日期须为 YYYY-MM-DD，且开始日期不能晚于结束日期';
            return Promise.resolve({ ok: false, error: importError.value });
        }

        importLoading.value = true;
        importError.value = '';
        const rid = requestId();

        return services.commitReconciliationBatch({
            requestId: rid,
            batchId: importBatchId.value,
            previewRev: importPreviewRev.value,
            eventIds: importSelectedEventIds.value.slice(),
            fileRanges,
        }).then((reply) => {
            const command = reply.data?.result;
            if (!reply.data?.success || !command) {
                throw { message: responseError(reply) || '提交失败' };
            }
            return waitForCommand(command);
        }).then(async (command) => {
            importCommand.value = command;
            await load();
            importFiles.value = [];
            importPreview.value = null;
            importSelectedEventIds.value = [];
            importBatchId.value = '';
            importPreviewRev.value = 0;
            page.value = 0;
            resetImportFileRanges();
            importLoading.value = false;
            go('result');
            return { ok: true };
        }).catch((error) => {
            importLoading.value = false;
            importError.value = errorText(error);
            return { ok: false, error: importError.value };
        });
    }

    function clearImportFlow(): void {
        importFiles.value = [];
        importPreview.value = null;
        importSelectedEventIds.value = [];
        importBatchId.value = '';
        importPreviewRev.value = 0;
        importCommand.value = null;
        importError.value = '';
        resetImportFileRanges();
    }

    // ---- 待核 / 分类 ----
    function resume(eventId: string): Promise<WorkspaceActionResult> {
        return runService(() => services.resolveReconciliationEvent({ eventId, action: 'resume' }));
    }

    function retryAll(): Promise<WorkspaceActionResult> {
        return runService(() => services.retryReconciliationReview());
    }

    function resolveConflict(fix: boolean): Promise<WorkspaceActionResult> {
        const eventId = snapshot.value?.view.review.conflict.eventId || '';
        return runService(() => services.resolveReconciliationEvent({ eventId, action: fix ? 'fix' : 'keep' }));
    }

    function editCategory(ids: string[], category: string, ruleMerchant?: string): Promise<WorkspaceActionResult> {
        return runService(() => services.editReconciliationTransactionCategory({
            transactionIds: ids,
            category,
            saveRule: !!ruleMerchant,
            ruleMerchant,
        }));
    }

    // ---- 对账单 / 期初 ----
    function setAnchor(acc: number, value: string): Promise<WorkspaceActionResult> {
        const accountId = accountIdByIndex(acc);
        if (!accountId) {
            return Promise.resolve({ ok: false, error: '账户不存在' });
        }
        return runService(() => services.setReconciliationAnchor({
            accountId,
            period: currentPeriod(),
            amount: value,
        }));
    }

    function previewOpening(acc: number): Promise<WorkspaceActionResult & { preview?: WorkspaceOpeningPreview }> {
        const accountId = accountIdByIndex(acc);
        if (!accountId) {
            return Promise.resolve({ ok: false, error: '账户不存在' });
        }
        return services.previewReconciliationOpening({ accountId, period: currentPeriod() }).then((reply) => {
            if (!reply.data?.success || !reply.data.result) {
                return { ok: false, error: responseError(reply) || '无法预览期初' };
            }
            return { ok: true, preview: reply.data.result };
        }).catch((error) => ({ ok: false, error: errorText(error) }));
    }

    function confirmOpening(acc: number, previewVersion: string, baseline: number, reason: string): Promise<WorkspaceActionResult> {
        const accountId = accountIdByIndex(acc);
        if (!accountId) {
            return Promise.resolve({ ok: false, error: '账户不存在' });
        }
        return runService(() => services.confirmReconciliationOpening({
            requestId: requestId(),
            accountId,
            period: currentPeriod(),
            previewVersion,
            baseline,
            reason,
        }));
    }

    function applyBase(acc: number, value: number, reason: string): Promise<WorkspaceActionResult> {
        return previewOpening(acc).then((preview) => {
            if (!preview.ok || !preview.preview) {
                return preview;
            }
            return confirmOpening(acc, preview.preview.previewVersion, value, reason);
        });
    }

    // ---- 批次撤销 / 重开 ----
    function loadUndoPreview(batchSeq: number): Promise<WorkspaceActionResult & { preview?: WorkspaceUndoPreview }> {
        return services.previewReconciliationUndo({ batchSeq }).then((reply) => {
            if (!reply.data?.success || !reply.data.result) {
                return { ok: false, error: responseError(reply) || '无法预览撤销影响' };
            }
            return { ok: true, preview: reply.data.result };
        }).catch((error) => ({ ok: false, error: errorText(error) }));
    }

    function undoBatch(batchSeq: number, eventIds: string[]): Promise<WorkspaceActionResult> {
        return runService(() => services.undoReconciliationBatch({
            requestId: requestId(),
            batchSeq,
            eventIds,
        }));
    }

    function reopenBatch(batchSeq: number): Promise<WorkspaceActionResult> {
        return runService(() => services.reopenReconciliationBatch({ requestId: requestId(), batchSeq }));
    }

    // ---- 投资 ----
    function storeValues(values: (string | null)[]): Promise<WorkspaceActionResult> {
        return runService(() => services.saveReconciliationValuations({ values }));
    }

    function changePlan(payload: { amount: string, frequency: string }): Promise<WorkspaceActionResult> {
        return runService(() => services.saveReconciliationPlan({
            mode: 'change',
            amount: payload.amount,
            frequency: payload.frequency,
        }));
    }

    function addPlan(payload: { product: string, amount: string, frequency: string }): Promise<WorkspaceActionResult> {
        return runService(() => services.saveReconciliationPlan({
            mode: 'add',
            product: payload.product,
            amount: payload.amount,
            frequency: payload.frequency,
        }));
    }

    function setPlanNote(note: string): Promise<WorkspaceActionResult> {
        return runService(() => services.setReconciliationPlanNote({ note }));
    }

    function assign(index: number, target: number): Promise<WorkspaceActionResult> {
        return runService(() => services.setReconciliationAllocations({ index, target }));
    }

    function setAlloc(alloc: number[]): Promise<WorkspaceActionResult> {
        return runService(() => services.setReconciliationAllocations({ alloc }));
    }

    // ---- 设置 ----
    function bindBroker(): Promise<WorkspaceActionResult> {
        return runService(() => services.bindReconciliationBroker());
    }

    function removeRule(merchant: string): Promise<WorkspaceActionResult> {
        return runService(() => services.removeReconciliationRule({ merchant }));
    }

    function toggleSuggestion(): Promise<WorkspaceActionResult> {
        const off = !(snapshot.value?.view.settings.modelSuggestionOff ?? false);
        return runService(() => services.setReconciliationSuggestion({ off }));
    }

    function clearFilters(): void {
        filterAccount.value = -1;
        channelFilter.value = '';
        verifyFilter.value = '';
        sourceFilter.value = '';
        categoryFilter.value = '';
        batchFilter.value = '';
    }

    return {
        snapshot, loading, errorMessage,
        screen, month, period, statsRangeMode, statsStartPeriod, statsEndPeriod,
        filterAccount, channelFilter, verifyFilter, sourceFilter, categoryFilter, batchFilter, eventMode,
        accountIndex, reviewTab, statsTab, investTab, savedFilter,
        importFiles, importBatchId, importPreviewRev, importPreview, importSelectedEventIds,
        importLoading, importError, importCommand, importAccountIds, importFileRanges, page, pageSize,
        meta, view, state, currentAccount, currentStatement,
        go, load, setPeriod, shiftCurrentPeriod, resetPeriod, setStatsRange,
        addImportFiles, removeImportFile, setImportFileKind, reuploadImportFile,
        getImportFileRange, setImportFileRange,
        analyzeImport, toggleImportEvent, selectAllImportEvents, clearImportSelection, commitImport, clearImportFlow,
        resume, retryAll, resolveConflict, editCategory,
        setAnchor, previewOpening, confirmOpening, applyBase,
        loadUndoPreview, undoBatch, reopenBatch,
        storeValues, changePlan, addPlan, setPlanNote, assign, setAlloc,
        bindBroker, removeRule, toggleSuggestion, clearFilters,
    };
});
