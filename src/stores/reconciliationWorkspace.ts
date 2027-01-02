import { ref, computed } from 'vue';
import { defineStore } from 'pinia';

import services from '@/lib/services.ts';
import { flowRangeOf, inferSourceKind, isValidFlowRange } from '@/lib/reconciliation.ts';
import { nextMonthOf, shiftPeriod } from '@/lib/reconciliationWorkspace.ts';
import { isMockModeEnabled } from '@/lib/server_settings.ts';

import type {
    ReconciliationReviewDecideRequest,
    WorkspaceOpeningPreview,
    WorkspaceReviewDetail,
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

interface PendingCommit {
    requestId: string;
    key: string;
    batchId: string;
    createdAt: number;
}

const PENDING_COMMIT_STORAGE_KEY = 'ezbookkeeping.reconciliation.pendingCommit';

function loadPendingCommits(): PendingCommit[] {
    try {
        const raw = window.localStorage.getItem(PENDING_COMMIT_STORAGE_KEY);
        if (!raw) {
            return [];
        }
        const parsed = JSON.parse(raw) as PendingCommit | PendingCommit[];
        const list = Array.isArray(parsed) ? parsed : [parsed];
        return list
            .filter((item) => item && item.requestId && item.key && item.batchId)
            .map((item) => ({ ...item, createdAt: item.createdAt || Date.now() }));
    } catch {
        return [];
    }
}

function savePendingCommits(value: PendingCommit[]): void {
    try {
        if (value.length > 0) {
            window.localStorage.setItem(PENDING_COMMIT_STORAGE_KEY, JSON.stringify(value));
        } else {
            window.localStorage.removeItem(PENDING_COMMIT_STORAGE_KEY);
        }
    } catch {
        // localStorage can be unavailable in private or embedded contexts; the
        // in-memory pending state still protects retries in this session.
    }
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
    // 服务端当前自然月；用于把选择器标签映射为“本月/上月/自定义月份”。
    const naturalCurrentPeriod = ref<string>('');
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
    const reviewFilter = ref<string>('all');
    const reviewSearch = ref<string>('');
    const reviewSource = ref<string>('');
    const reviewAccount = ref<string>('');
    const reviewDetail = ref<WorkspaceReviewDetail | null>(null);
    const reviewDetailEventId = ref<string>('');
    const reviewDetailLoading = ref<boolean>(false);
    const reviewActionLoading = ref<boolean>(false);
    const statsTab = ref<number>(0);
    const investTab = ref<number>(0);
    const savedFilter = ref<unknown[] | null>(null);

    // 导入流程状态
    const importFiles = ref<ImportFileEntry[]>([]);
    const importBatchId = ref<string>('');
    const importContextVersion = ref(0);
    const importPreviewRev = ref<number>(0);
    const importPreview = ref<ReconciliationPreviewResponse | null>(null);
    const importSelectedEventIds = ref<string[]>([]);
    const importLoading = ref<boolean>(false);
    let importLoadingOwner = 0;
    const importError = ref<string>('');
    const importCommand = ref<ReconciliationCommand | null>(null);
    const recoveredCommands = ref<ReconciliationCommand[]>([]);
    const importAccountIds = ref<string[]>([]);
    const importFileAccounts = ref<Record<string, string>>({});
    const importFileRanges = ref<Record<string, { start: string; end: string }>>({});
    const pendingCommits = ref<PendingCommit[]>(loadPendingCommits());
    let pendingRecoveryInFlight = false;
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
            if (!current) {
                naturalCurrentPeriod.value = meta.period || `${meta.year}-${String(meta.month).padStart(2, '0')}`;
            }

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
            void recoverPendingCommits();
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
        importFileAccounts.value = {};
    }

    function setImportFileRangesFromPreview(files: { fileId: string, rangeStart?: string, rangeEnd?: string, declaredRange?: string, range?: string }[]): void {
        const next: Record<string, { start: string; end: string }> = {};
        for (const file of files) {
            next[file.fileId] = flowRangeOf(file);
        }
        importFileRanges.value = next;
    }

    function setImportFileAccountsFromPreview(files: { fileId: string, accountId?: string }[]): void {
        const next: Record<string, string> = {};
        for (const file of files) {
            if (file.accountId) {
                next[file.fileId] = file.accountId;
            }
        }
        importFileAccounts.value = next;
    }

    function setImportFileAccount(fileId: string, accountId: string): void {
        importContextVersion.value++;
        importFileAccounts.value = {
            ...importFileAccounts.value,
            [fileId]: accountId,
        };
        if (importError.value) {
            importError.value = '';
        }
    }

    function getImportFileRange(fileId: string): { start: string; end: string } {
        return importFileRanges.value[fileId] ?? { start: '', end: '' };
    }

    function setImportFileRange(fileId: string, field: 'start' | 'end', value: string): void {
        importContextVersion.value++;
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
        importContextVersion.value++;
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
        importContextVersion.value++;
        importFiles.value = importFiles.value.filter((f) => f.fileId !== fileId);
        importPreview.value = null;
        importSelectedEventIds.value = [];
        importPreviewRev.value = 0;
        importBatchId.value = '';
        resetImportFileRanges();
    }

    function setImportFileKind(fileId: string, kind: ReconciliationSourceKind): void {
        importContextVersion.value++;
        const entry = importFiles.value.find((f) => f.fileId === fileId);
        if (entry) {
            entry.kind = kind;
        }
    }

    function reuploadImportFile(fileId: string, file: File): void {
        importContextVersion.value++;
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
        importContextVersion.value++;
        if (importFiles.value.length === 0) {
            return Promise.resolve({ ok: false, error: '请选择来源文件' });
        }
        importLoading.value = true;
        importError.value = '';
        importPreview.value = null;
        importSelectedEventIds.value = [];
        resetImportFileRanges();
        page.value = 0;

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
                return services.analyzeReconciliationBatch({
                    batchId,
                    fileIds,
                    accountIds: [],
                    requireAccountConfirmation: true,
                });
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
                setImportFileAccountsFromPreview(previewResult.files);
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

    function confirmImportAccounts(): Promise<WorkspaceActionResult> {
        const preview = importPreview.value;
        const batchId = importBatchId.value;
        if (!preview || !batchId) {
            return Promise.resolve({ ok: false, error: 'No import preview is available' });
        }
        const files = preview.files.filter((file) => file.status === 'ok');
        if (files.length === 0) {
            return Promise.resolve({ ok: false, error: 'No parsed files are available for account confirmation' });
        }
        const confirmations = files.map((file) => {
            const accountId = importFileAccounts.value[file.fileId] || '';
            const range = getImportFileRange(file.fileId);
            return { fileId: file.fileId, accountId, start: range.start, end: range.end };
        });
        if (confirmations.some((item) => !item.accountId)) {
            importError.value = '请为每份账单确认账户';
            return Promise.resolve({ ok: false, error: importError.value });
        }
        if (confirmations.some((item) => !isValidFlowRange(item))) {
            importError.value = '流水开始和结束日期须为 YYYY-MM-DD，且开始日期不能晚于结束日期';
            return Promise.resolve({ ok: false, error: importError.value });
        }
        const owner = ++importLoadingOwner;
        importLoading.value = true;
        importError.value = '';
        return services.confirmReconciliationAccounts({
            batchId,
            previewRev: importPreviewRev.value,
            files: confirmations,
        }).then((reply) => {
            const result = reply.data?.result;
            if (!reply.data?.success || !result) {
                throw { message: responseError(reply) || '无法确认账户' };
            }
            importPreview.value = result;
            importPreviewRev.value = result.previewRev;
            importSelectedEventIds.value = defaultImportEventIds(result.events);
            setImportFileRangesFromPreview(result.files);
            setImportFileAccountsFromPreview(result.files);
            if (owner === importLoadingOwner) {
                importLoading.value = false;
            }
            go('entry');
            return { ok: true };
        }).catch((error) => {
            if (owner === importLoadingOwner) {
                importLoading.value = false;
            }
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

    function commitPayloadKey(batchId: string, previewRev: number, eventIds: string[], fileRanges: { fileId: string; start: string; end: string }[]): string {
        const sortedEvents = eventIds.slice().sort();
        const sortedRanges = fileRanges
            .slice()
            .sort((a, b) => a.fileId.localeCompare(b.fileId) || a.start.localeCompare(b.start) || a.end.localeCompare(b.end));
        return JSON.stringify({ batchId, previewRev, eventIds: sortedEvents, fileRanges: sortedRanges });
    }

    function setPendingCommits(value: PendingCommit[]): void {
        pendingCommits.value = value;
        savePendingCommits(value);
    }

    function addPendingCommit(value: PendingCommit): void {
        setPendingCommits([...pendingCommits.value, value]);
    }

    function removePendingCommit(requestId: string, batchId: string): void {
        setPendingCommits(pendingCommits.value.filter((item) => item.requestId !== requestId || item.batchId !== batchId));
    }

    async function finishCommit(command: ReconciliationCommand, expectedContextVersion?: number, loadingOwner?: number): Promise<WorkspaceActionResult> {
        const contextVersion = expectedContextVersion ?? importContextVersion.value;
        const commandBatchId = command.batchId ?? '';
        await load();
        if (contextVersion !== importContextVersion.value ||
            (importBatchId.value && commandBatchId && importBatchId.value !== commandBatchId) ||
            (commandBatchId && importBatchId.value !== commandBatchId && importFiles.value.length > 0)) {
            recoveredCommands.value = [...recoveredCommands.value, command];
            if (loadingOwner !== undefined && loadingOwner === importLoadingOwner) {
                importLoading.value = false;
            }
            return { ok: true };
        }
        importCommand.value = command;
        importFiles.value = [];
        importPreview.value = null;
        importSelectedEventIds.value = [];
        importBatchId.value = '';
        importPreviewRev.value = 0;
        page.value = 0;
        resetImportFileRanges();
        if (loadingOwner === undefined || loadingOwner === importLoadingOwner) {
            importLoading.value = false;
        }
        go('result');
        return { ok: true };
    }

    async function recoverPendingCommit(rid: string, batchId: string): Promise<ReconciliationCommand | null> {
        try {
            const reply = await services.getReconciliationProgress({ requestId: rid, commandId: '' });
            const command = reply.data?.result;
            if (!reply.data?.success || !command || command.requestId !== rid || command.batchId !== batchId) {
                return null;
            }
            return await waitForCommand(command);
        } catch {
            return null;
        }
    }

    async function recoverPendingCommits(): Promise<boolean> {
        if (pendingRecoveryInFlight || pendingCommits.value.length === 0) {
            return false;
        }
        pendingRecoveryInFlight = true;
        try {
            const recoveryContextVersion = importContextVersion.value;
            let recoveredCommand: ReconciliationCommand | null = null;
            let recoveredBatchId = '';
            for (const pending of [...pendingCommits.value]) {
                const recovered = await recoverPendingCommit(pending.requestId, pending.batchId);
                if (recovered) {
                    removePendingCommit(pending.requestId, pending.batchId);
                    const activeBatchId = importBatchId.value;
                    const hasActiveContext = !!activeBatchId || importFiles.value.length > 0;
                    if (!recoveredCommand && (!hasActiveContext || activeBatchId === pending.batchId)) {
                        recoveredCommand = recovered;
                        recoveredBatchId = pending.batchId;
                    } else {
                        recoveredCommands.value = [...recoveredCommands.value, recovered];
                    }
                }
            }
            if (recoveredCommand) {
                const hasActiveContext = !!importBatchId.value || importFiles.value.length > 0;
                if (!hasActiveContext || importBatchId.value === recoveredBatchId) {
                    await finishCommit(recoveredCommand, recoveryContextVersion);
                    return true;
                }
                recoveredCommands.value = [...recoveredCommands.value, recoveredCommand];
                return false;
            }
            return false;
        } finally {
            pendingRecoveryInFlight = false;
        }
    }

    async function commitImport(): Promise<WorkspaceActionResult> {
        if (!importPreview.value || importSelectedEventIds.value.length === 0) {
            return { ok: false, error: '请选择要入账的事件' };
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
            return { ok: false, error: importError.value };
        }

        const batchId = importBatchId.value;
        const commitContextVersion = importContextVersion.value;
        const key = commitPayloadKey(batchId, importPreviewRev.value, importSelectedEventIds.value, fileRanges);
        let pending = pendingCommits.value.find((item) => item.key === key && item.batchId === batchId);
        if (!pending) {
            pending = { requestId: requestId(), key, batchId, createdAt: Date.now() };
            addPendingCommit(pending);
        }
        const rid = pending.requestId;
        const loadingOwner = ++importLoadingOwner;
        importLoading.value = true;
        importError.value = '';

        try {
            const reply = await services.commitReconciliationBatch({
                requestId: rid,
                batchId,
                previewRev: importPreviewRev.value,
                eventIds: importSelectedEventIds.value.slice(),
                fileRanges,
            });
            const command = reply.data?.result;
            if (!reply.data?.success || !command) {
                throw { message: responseError(reply) || '提交失败' };
            }
            const finished = await waitForCommand(command);
            removePendingCommit(rid, batchId);
            return await finishCommit(finished, commitContextVersion, loadingOwner);
        } catch (error) {
            // The request may have reached the server even when the response was
            // lost. Query the original request id before allowing a new attempt.
            const recovered = await recoverPendingCommit(rid, batchId);
            if (recovered) {
                removePendingCommit(rid, batchId);
                return await finishCommit(recovered, commitContextVersion, loadingOwner);
            }
            if (loadingOwner === importLoadingOwner && commitContextVersion === importContextVersion.value) {
                importLoading.value = false;
                importError.value = errorText(error);
            }
            return { ok: false, error: errorText(error) };
        }
    }

    function clearImportFlow(): void {
        importContextVersion.value++;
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

    function setReviewFilter(key: string): void {
        reviewFilter.value = key || 'all';
    }

    function openReviewDetail(eventId: string): Promise<void> {
        reviewDetailEventId.value = eventId;
        reviewDetailLoading.value = true;
        return services.getReconciliationReviewDetail(eventId).then((reply) => {
            if (!reply.data?.success || !reply.data.result) {
                reviewDetail.value = null;
                return;
            }
            reviewDetail.value = reply.data.result.detail;
        }).catch(() => {
            reviewDetail.value = null;
        }).finally(() => {
            if (reviewDetailEventId.value === eventId) {
                reviewDetailLoading.value = false;
            }
        });
    }

    function closeReviewDetail(): void {
        reviewDetailEventId.value = '';
        reviewDetail.value = null;
        reviewDetailLoading.value = false;
    }

    function decideReview(req: Omit<ReconciliationReviewDecideRequest, 'requestId' | 'eventId'> & { eventId?: string }): Promise<WorkspaceActionResult> {
        const eventId = req.eventId || reviewDetailEventId.value || reviewDetail.value?.event.eventId || '';
        if (!eventId) {
            return Promise.resolve({ ok: false, error: '未选择事件' });
        }
        const detailEventId = reviewDetailEventId.value;
        const action = req.action;
        reviewActionLoading.value = true;
        return runService(() => services.decideReconciliationReviewEvent({
            requestId: requestId(),
            eventId,
            action,
            candidateId: req.candidateId,
            accountId: req.accountId,
            components: req.components,
        })).then(async (result) => {
            reviewActionLoading.value = false;
            if (!result.ok) {
                return result;
            }
            if ((action === 'hold' || action === 'unhold') && detailEventId && reviewDetailEventId.value === detailEventId) {
                await openReviewDetail(detailEventId);
            } else if (action !== 'hold' && action !== 'unhold' && reviewDetailEventId.value === detailEventId) {
                closeReviewDetail();
            }
            return result;
        }).catch((error) => {
            reviewActionLoading.value = false;
            return { ok: false, error: errorText(error) };
        });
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
        screen, month, period, naturalCurrentPeriod, statsRangeMode, statsStartPeriod, statsEndPeriod,
        filterAccount, channelFilter, verifyFilter, sourceFilter, categoryFilter, batchFilter, eventMode,
        accountIndex, reviewTab, reviewFilter, reviewSearch, reviewSource, reviewAccount,
        reviewDetail, reviewDetailEventId, reviewDetailLoading, reviewActionLoading,
        statsTab, investTab, savedFilter,
        importFiles, importBatchId, importPreviewRev, importPreview, importSelectedEventIds,
        importLoading, importError, importCommand, recoveredCommands, importAccountIds, importFileAccounts, importFileRanges, page, pageSize,
        meta, view, state, currentAccount, currentStatement,
        go, load, setPeriod, shiftCurrentPeriod, resetPeriod, setStatsRange,
        addImportFiles, removeImportFile, setImportFileKind, reuploadImportFile,
        getImportFileRange, setImportFileRange,
        setImportFileAccount, analyzeImport, confirmImportAccounts,
        toggleImportEvent, selectAllImportEvents, clearImportSelection, commitImport, clearImportFlow,
        resume, retryAll, resolveConflict, setReviewFilter, openReviewDetail, closeReviewDetail, decideReview, editCategory,
        setAnchor, previewOpening, confirmOpening, applyBase,
        loadUndoPreview, undoBatch, reopenBatch,
        storeValues, changePlan, addPlan, setPlanNote, assign, setAlloc,
        bindBroker, removeRule, toggleSuggestion, clearFilters,
    };
});
