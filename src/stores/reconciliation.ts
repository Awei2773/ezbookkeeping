import { ref } from 'vue';
import { defineStore } from 'pinia';

import type {
    ReconciliationPreviewEvent,
    ReconciliationPreviewFile,
    ReconciliationPreviewCounts,
    ReconciliationPreviewResponse,
    ReconciliationCommand,
} from '@/models/reconciliation.ts';

import services from '@/lib/services.ts';

export interface ReconciliationSourceFile {
    fileId: string;
    kind: 'savings' | 'card' | 'wechat' | 'alipay';
    name?: string;
    size?: number;
}

/**
 * 多源对账流程 store：分析并读取预览 → 一次确认提交。
 * 复用 services 的 axios 封装，错误以 Error/消息向上抛给组件处理。
 */
export const useReconciliationStore = defineStore('reconciliation', () => {
    const batchId = ref<string>('');
    const previewRev = ref<number>(0);
    const sourceCount = ref<number>(0);
    const counts = ref<ReconciliationPreviewCounts>({ total: 0, new: 0, merge: 0, question: 0, ignore: 0 });
    const files = ref<ReconciliationPreviewFile[]>([]);
    const events = ref<ReconciliationPreviewEvent[]>([]);
    const command = ref<ReconciliationCommand | undefined>(undefined);

    function defaultSelectedIds(): string[] {
        return events.value
            .filter((e) => e.group === 'new' || e.group === 'merge')
            .map((e) => e.eventId);
    }

    function analyze(sourceFiles: ReconciliationSourceFile[]): Promise<ReconciliationPreviewResponse> {
        return new Promise((resolve, reject) => {
            services.createReconciliationBatch().then((r1) => {
                const d1 = r1.data;
                if (!d1 || !d1.success || !d1.result) {
                    reject({ message: 'Unable to create reconciliation batch' });
                    return;
                }
                const id = d1.result.batchId;
                batchId.value = id;

                const uploads = sourceFiles.map((f) => services.uploadReconciliationFile({ batchId: id, fileId: f.fileId, kind: f.kind, name: f.name, size: f.size }));
                Promise.all(uploads).then(() => {
                    services.analyzeReconciliationBatch({ batchId: id, fileIds: sourceFiles.map((f) => f.fileId) }).then((r2) => {
                        const d2 = r2.data;
                        if (!d2 || !d2.success || !d2.result) {
                            reject({ message: 'Unable to analyze reconciliation batch' });
                            return;
                        }
                        const rev = d2.result.batchRev;
                        previewRev.value = rev;

                        services.getReconciliationPreview(id, rev).then((r3) => {
                            const d3 = r3.data;
                            if (!d3 || !d3.success || !d3.result) {
                                reject({ message: 'Unable to load reconciliation preview' });
                                return;
                            }
                            previewRev.value = d3.result.previewRev;
                            sourceCount.value = d3.result.sourceCount;
                            counts.value = d3.result.counts;
                            files.value = d3.result.files;
                            events.value = d3.result.events;
                            resolve(d3.result);
                        }).catch(reject);
                    }).catch(reject);
                }).catch(reject);
            }).catch(reject);
        });
    }

    function commit(eventIds: string[], requestId: string): Promise<ReconciliationCommand> {
        return new Promise((resolve, reject) => {
            services.commitReconciliationBatch({
                requestId,
                batchId: batchId.value,
                previewRev: previewRev.value,
                eventIds,
            }).then((r) => {
                const d = r.data;
                if (!d || !d.success || !d.result) {
                    reject({ message: 'Unable to commit reconciliation batch' });
                    return;
                }
                command.value = d.result;
                resolve(d.result);
            }).catch(reject);
        });
    }

    function reset(): void {
        batchId.value = '';
        previewRev.value = 0;
        sourceCount.value = 0;
        counts.value = { total: 0, new: 0, merge: 0, question: 0, ignore: 0 };
        files.value = [];
        events.value = [];
        command.value = undefined;
    }

    return { batchId, previewRev, sourceCount, counts, files, events, command, defaultSelectedIds, analyze, commit, reset };
});