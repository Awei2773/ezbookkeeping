<template>
    <div>
        <div class="recon-title">
            <div>
                <h1>{{ tt('Import Preview') }}</h1>
                <div class="recon-muted">{{ preview ? preview.batchId : '' }}</div>
            </div>
            <v-spacer />
            <v-btn variant="text" :disabled="store.importLoading" @click="store.go('import')">{{ tt('Change Files') }}</v-btn>
        </div>

        <v-alert v-if="store.importError" type="error" variant="tonal" density="compact" class="mb-3">
            {{ store.importError }}
        </v-alert>
        <v-progress-linear v-if="store.importLoading" indeterminate class="mb-3" />

        <template v-if="preview">
            <div class="recon-metrics">
                <div class="recon-metric">
                    <div class="recon-muted">{{ tt('Source') }}</div>
                    <div class="num">{{ preview.sourceCount }}</div>
                    <div class="recon-muted">{{ tt('Events') }} {{ preview.counts.total }}</div>
                </div>
                <div class="recon-metric">
                    <div class="recon-muted">{{ tt('Selected Events') }}</div>
                    <div class="num">{{ selectedEvents.length }} / {{ selectableEvents.length }}</div>
                    <div class="recon-muted">{{ tt('New And Merge') }}</div>
                </div>
                <div class="recon-metric">
                    <div class="recon-muted">{{ tt('Expected New Rows') }}</div>
                    <div class="num">{{ selectedNewRows }}</div>
                    <div class="recon-muted">{{ tt('Evidence Only') }} {{ selectedMergeCount }}</div>
                </div>
            </div>

            <!-- 每份文件的解析结果 -->
            <v-card variant="outlined" class="mb-3">
                <v-card-title>{{ tt('Files') }} · {{ preview.files.length }}</v-card-title>
                <v-card-text>
                    <div class="text-caption text-medium-emphasis mb-2">{{ tt('Flow Range Hint') }}</div>
                    <div style="overflow-x: auto;">
                        <v-table density="compact">
                            <thead>
                                <tr>
                                    <th>{{ tt('File') }}</th>
                                    <th>{{ tt('Source') }}</th>
                                    <th>{{ tt('Flow Range') }}</th>
                                    <th>{{ tt('Template') }}</th>
                                    <th>{{ tt('Pages') }}</th>
                                    <th>{{ tt('Count') }}</th>
                                    <th>{{ tt('Total') }}</th>
                                    <th>{{ tt('Status') }}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="f in preview.files" :key="f.fileId">
                                    <td>
                                        {{ f.name || f.fileId }}
                                        <div v-if="f.duplicate" class="text-caption text-medium-emphasis">{{ f.note }}</div>
                                    </td>
                                    <td>{{ kindLabel(f.kind) }}</td>
                                    <td>
                                        <div class="flow-range">
                                            <input class="flow-range-input"
                                                   :class="{ 'flow-range-invalid': isRangeInvalid(f.fileId) }"
                                                   type="text" maxlength="10" placeholder="YYYY-MM-DD"
                                                   :aria-label="`${tt('Start Date')} ${f.name || f.fileId}`"
                                                   :value="store.getImportFileRange(f.fileId).start"
                                                   @input="setFlowRange(f.fileId, 'start', $event)" />
                                            <span class="flow-range-separator">至</span>
                                            <input class="flow-range-input"
                                                   :class="{ 'flow-range-invalid': isRangeInvalid(f.fileId) }"
                                                   type="text" maxlength="10" placeholder="YYYY-MM-DD"
                                                   :aria-label="`${tt('End Date')} ${f.name || f.fileId}`"
                                                   :value="store.getImportFileRange(f.fileId).end"
                                                   @input="setFlowRange(f.fileId, 'end', $event)" />
                                        </div>
                                    </td>
                                    <td>{{ f.template || '—' }}</td>
                                    <td>{{ f.pages ?? '—' }}</td>
                                    <td>{{ f.count ?? '—' }}</td>
                                    <td>{{ f.total ?? '—' }}</td>
                                    <td>
                                        <template v-if="f.status === 'ok'">{{ tt('Parsed') }}</template>
                                        <span v-else class="text-error">{{ f.error || f.status }}</span>
                                    </td>
                                </tr>
                            </tbody>
                        </v-table>
                    </div>

                    <div v-if="failedList.length > 0" class="mt-3 pa-3"
                         style="background: rgba(229, 57, 53, 0.06); border-radius: 6px;">
                        <div class="font-weight-medium mb-1 text-error">{{ tt('Failed Files') }} ({{ failedList.length }})</div>
                        <div v-for="f in failedList" :key="f.fileId" class="d-flex align-center flex-wrap ga-2 mb-1">
                            <span class="text-body-2">
                                {{ f.name }} · <span class="text-caption text-medium-emphasis">{{ f.error }}</span>
                            </span>
                            <v-btn size="x-small" variant="outlined" color="primary" :disabled="store.importLoading"
                                   @click="requestReupload(f.fileId)">
                                {{ tt('Re-upload') }}
                            </v-btn>
                        </div>
                        <div class="text-caption text-medium-emphasis">失败文件已隔离，不影响其余文件确认入账</div>
                    </div>
                </v-card-text>
            </v-card>

            <!-- 预览事件分组 -->
            <v-tabs v-model="tab" density="compact" class="mb-2">
                <v-tab :key="g.key" :value="g.key" v-for="g in groupTabs">
                    {{ tt(g.label) }} {{ preview.counts[g.key] }}
                </v-tab>
            </v-tabs>

            <div class="recon-tools">
                <v-btn size="small" variant="outlined" @click="store.selectAllImportEvents()">{{ tt('Select All Across Pages') }}</v-btn>
                <v-btn size="small" variant="outlined" @click="store.clearImportSelection()">{{ tt('Select None') }}</v-btn>
                <v-select density="compact" hide-details variant="outlined" style="max-width: 140px;"
                          :label="tt('Rows Per Page')" :items="[50, 10]" v-model="store.pageSize" />
            </div>

            <v-card variant="outlined" class="mb-3">
                <v-card-text>
                    <div v-if="visibleEvents.length === 0" class="recon-muted">{{ tt('No Records In This Group') }}</div>
                    <div class="recon-row" v-for="e in visibleEvents" :key="e.eventId">
                        <div class="d-flex align-center ga-3">
                            <v-checkbox-btn v-if="e.selectable" :model-value="store.importSelectedEventIds.includes(e.eventId)"
                                            @update:model-value="store.toggleImportEvent(e.eventId)" />
                            <v-icon v-else :icon="mdiMinusCircleOutline" size="18" class="text-medium-emphasis" />
                            <div>
                                <div class="font-weight-medium">{{ eventDisplayName(e) }}</div>
                                <div v-if="showEventDescription(e)" class="recon-muted">{{ e.description }}</div>
                                <div v-if="e.note" class="recon-muted">{{ e.note }}</div>
                                <div v-if="e.reason && e.reason !== e.description && e.reason !== e.name" class="recon-muted">{{ e.reason }}</div>
                            </div>
                        </div>
                        <div class="text-right">
                            <div class="recon-amount" :class="e.amount > 0 ? 'recon-green' : 'recon-red'">
                                {{ formatAmount(e.amount) }}
                            </div>
                            <div class="recon-muted">{{ e.category }}</div>
                        </div>
                    </div>
                </v-card-text>
            </v-card>

            <div class="recon-tools" v-if="groupEvents.length > store.pageSize">
                <v-btn size="small" variant="outlined" :disabled="store.page === 0" @click="store.page--">{{ tt('Previous Page') }}</v-btn>
                <span class="recon-muted">{{ store.page + 1 }} / {{ totalPages }}</span>
                <v-btn size="small" variant="outlined" :disabled="store.page + 1 >= totalPages" @click="store.page++">{{ tt('Next Page') }}</v-btn>
            </div>

            <v-card variant="outlined" class="mb-3" v-if="impactRows.length > 0">
                <v-card-title>{{ tt('Account Changes Of Selected Transactions') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row" v-for="ic in impactRows" :key="ic.accountId">
                        <div>{{ ic.accountName }}</div>
                        <div class="recon-amount" :class="ic.net > 0 ? 'recon-green' : 'recon-red'">{{ formatAmount(ic.net) }}</div>
                    </div>
                </v-card-text>
            </v-card>

            <v-alert v-if="badDependency" type="error" variant="tonal" class="mb-3">
                <div class="font-weight-medium mb-1">{{ tt('Refund Missing Original Entry') }}</div>
                <div class="recon-muted">{{ tt('Select the original expense first or deselect this refund') }}</div>
            </v-alert>
            <v-alert v-else-if="selectedEvents.length === 0" type="info" variant="tonal" class="mb-3">
                <div class="font-weight-medium mb-1">{{ tt('No Events Selected') }}</div>
                <div class="recon-muted">{{ tt('Unselected events stay in pending review') }}</div>
            </v-alert>

            <v-card v-if="selectedEvents.length > 0 && !badDependency" variant="outlined" class="pa-4 d-flex flex-wrap align-center ga-3">
                <div class="flex-grow-1">
                    <div class="font-weight-medium">
                        {{ tt('New') }} {{ selectedNewRows }} {{ tt('Rows') }} ·
                        {{ tt('Merge') }} {{ selectedMergeCount }} {{ tt('Rows') }} ·
                        {{ tt('Question') }} {{ preview.counts.question }} {{ tt('Rows') }}
                    </div>
                    <div class="recon-muted">{{ tt('Merge only adds evidence; questions stay pending') }}</div>
                </div>
                <v-btn variant="outlined" :disabled="store.importLoading" @click="store.go('import')">{{ tt('Change Files') }}</v-btn>
                <v-btn color="primary" variant="flat" :disabled="store.importLoading" @click="commit">
                    {{ selectedNewRows > 0 ? `${tt('Confirm Import')} (${selectedNewRows})` : `${tt('Confirm Merge')} (${selectedMergeCount})` }}
                </v-btn>
            </v-card>

            <input ref="fileInput" type="file" class="d-none" @change="onReuploadChange" />
        </template>

        <v-card v-else-if="!store.importLoading" variant="outlined">
            <v-card-text>
                <div class="recon-muted mb-3">{{ tt('No Files Selected') }}</div>
                <v-btn color="primary" variant="flat" @click="store.go('import')">{{ tt('Select Files') }}</v-btn>
            </v-card-text>
        </v-card>
    </div>
</template>

<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue';
import { mdiMinusCircleOutline } from '@mdi/js';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import {
    failedFiles,
    isValidFlowRange,
} from '@/lib/reconciliation.ts';
import type { ReconciliationPreviewEvent, ReconciliationSourceKind } from '@/models/reconciliation.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();
const fileInput = useTemplateRef<HTMLInputElement>('fileInput');

const tab = ref<'new' | 'merge' | 'question' | 'ignore'>('new');
const replacingFileId = ref<string | null>(null);

const groupTabs: { key: 'new' | 'merge' | 'question' | 'ignore'; label: string }[] = [
    { key: 'new', label: 'New' },
    { key: 'merge', label: 'Merge' },
    { key: 'question', label: 'Question' },
    { key: 'ignore', label: 'Ignore' },
];

const KIND_LABELS: Record<ReconciliationSourceKind, string> = {
    savings: '招行储蓄卡',
    card: '招行信用卡',
    wechat: '微信支付',
    alipay: '支付宝',
};

const preview = computed(() => store.importPreview);
const events = computed<ReconciliationPreviewEvent[]>(() => preview.value?.events ?? []);
const failedList = computed(() => failedFiles(preview.value?.files ?? []));
const selectableEvents = computed(() => events.value.filter((e) => e.selectable));
const selectedEvents = computed(() => events.value.filter((e) => store.importSelectedEventIds.includes(e.eventId)));

const selectedNewRows = computed(() => selectedEvents.value
    .filter((e) => e.group === 'new')
    .reduce((total, e) => total + (e.newRowCount ?? 1), 0));
const selectedMergeCount = computed(() => selectedEvents.value.filter((e) => e.group === 'merge').length);

function isEmptyDisplayValue(value: string | undefined): boolean {
    const trimmed = (value ?? '').trim();
    return trimmed === '' || /^[/／\-—–\s]+$/.test(trimmed);
}

function eventDisplayName(event: ReconciliationPreviewEvent): string {
    if (!isEmptyDisplayValue(event.name)) {
        return (event.name ?? '').trim();
    }
    if (!isEmptyDisplayValue(event.description)) {
        return (event.description ?? '').trim();
    }
    switch (event.source) {
        case 'wechat':
            return tt('WeChat Pay');
        case 'alipay':
            return tt('Alipay');
        case 'savings':
            return tt('Savings Account');
        case 'card':
            return tt('Credit Card');
        default:
            return tt('Transaction');
    }
}

function showEventDescription(event: ReconciliationPreviewEvent): boolean {
    if (isEmptyDisplayValue(event.description)) {
        return false;
    }
    const description = (event.description ?? '').trim();
    return description !== (event.name ?? '').trim();
}

const badDependency = computed(() => selectedEvents.value.some((e) => {
    if (!e.dependsOn || e.dependencyReady) {
        return false;
    }
    return !store.importSelectedEventIds.includes(e.dependsOn);
}));

const groupEvents = computed(() => events.value.filter((e) => e.group === tab.value));
const visibleEvents = computed(() => {
    const from = store.page * store.pageSize;
    return groupEvents.value.slice(from, from + store.pageSize);
});
const totalPages = computed(() => Math.max(1, Math.ceil(groupEvents.value.length / store.pageSize)));

const impactRows = computed(() => {
    return preview.value?.summary?.accountImpacts ?? [];
});

watch(tab, () => {
    store.page = 0;
});

function kindLabel(kind: ReconciliationSourceKind): string {
    return KIND_LABELS[kind] || kind;
}

function formatAmount(amount: number): string {
    return (amount < 0 ? '-' : '+') + (Math.abs(amount) / 100).toFixed(2);
}

function isRangeInvalid(fileId: string): boolean {
    const range = store.getImportFileRange(fileId);
    return !!(range.start || range.end) && !isValidFlowRange(range);
}

function setFlowRange(fileId: string, field: 'start' | 'end', event: Event): void {
    store.setImportFileRange(fileId, field, (event.target as HTMLInputElement).value.trim());
}

function requestReupload(fileId: string): void {
    replacingFileId.value = fileId;
    fileInput.value?.click();
}

function onReuploadChange(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files ? input.files[0] : null;
    const fileId = replacingFileId.value;
    input.value = '';
    replacingFileId.value = null;
    if (!file || !fileId) {
        return;
    }
    store.reuploadImportFile(fileId, file);
    store.analyzeImport().then((result) => {
        if (!result.ok && result.error) {
            store.importError = result.error;
        }
    });
}

function commit(): void {
    store.commitImport().then((result) => {
        if (!result.ok && result.error) {
            store.importError = result.error;
        }
    });
}
</script>

<style scoped>
.flow-range {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
}

.flow-range-input {
    width: 112px;
    height: 30px;
    padding: 0 8px;
    border: 1px solid rgba(0, 0, 0, 0.38);
    border-radius: 4px;
    background: transparent;
    color: rgb(var(--v-theme-on-surface));
    font: inherit;
    font-size: 12px;
}

.flow-range-input:focus {
    outline: none;
    border-color: rgb(var(--v-theme-primary));
}

.flow-range-invalid {
    border-color: rgb(var(--v-theme-error));
}

.flow-range-separator {
    color: rgba(var(--v-theme-on-surface), 0.6);
    font-size: 12px;
}
</style>
