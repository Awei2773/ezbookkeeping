<template>
    <v-dialog :persistent="loading" v-model="showState" max-width="820">
        <one-column-dialog-layout
            :title="tt('Reconciliation Import')"
            :cancel-button-title="tt('Cancel')"
            :disabled="loading"
            :loading="loading"
            @cancel="close()">
            <template #toolbar>
                <v-btn v-if="step === 'files'" class="ms-2" color="primary" variant="outlined"
                       :disabled="loading || pickedFiles.length === 0" @click="analyze">
                    {{ tt('Analyze') }}
                </v-btn>
                <v-btn v-if="step === 'preview'" class="ms-2" color="primary" variant="outlined"
                       :disabled="loading || selectedIds.length === 0" @click="submit">
                    {{ tt('Confirm Import') }} ({{ selectedIds.length }})
                </v-btn>
            </template>
            <template #content>
                <!-- P1 文件与覆盖：选择来源文件 -->
                <div v-if="step === 'files'">
                    <div class="d-flex align-center flex-wrap ga-2 mb-3">
                        <v-btn color="primary" variant="tonal" size="small" @click="pickFiles">
                            {{ tt('Select Files') }}
                        </v-btn>
                        <v-btn color="default" variant="outlined" size="small" @click="loadSamples">
                            {{ tt('Load Sample Files') }}
                        </v-btn>
                        <span class="text-caption text-medium-emphasis">{{ tt('Select source files') }}</span>
                    </div>

                    <div class="drop-zone mb-3 text-center text-body-2 text-medium-emphasis"
                         @dragover.prevent @drop.prevent="onDrop">
                        拖放文件到此处，或点击「{{ tt('Select Files') }}」选择招行储蓄卡 PDF / 招行信用卡 PDF / 微信 XLSX / 支付宝 CSV
                    </div>

                    <div v-if="pickedFiles.length === 0" class="text-body-2 text-medium-emphasis">
                        {{ tt('No files selected') }}
                    </div>
                    <v-table v-else density="compact">
                        <thead>
                            <tr>
                                <th>{{ tt('File') }}</th>
                                <th>{{ tt('Size') }}</th>
                                <th>{{ tt('Source Type') }}</th>
                                <th></th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="f in pickedFiles" :key="f.fileId">
                                <td>{{ f.name }}</td>
                                <td>{{ formatSize(f.size) }}</td>
                                <td style="max-width: 180px;">
                                    <v-select v-model="f.kind" :items="kindOptions" density="compact"
                                              hide-details variant="outlined"/>
                                </td>
                                <td>
                                    <v-btn variant="text" size="small" color="error" @click="removeFile(f.fileId)">
                                        {{ tt('Remove') }}
                                    </v-btn>
                                </td>
                            </tr>
                        </tbody>
                    </v-table>
                    <input ref="fileInput" type="file" multiple class="d-none" @change="onFileChange" />
                </div>

                <!-- P2 导入预览 -->
                <div v-if="step === 'preview'">
                    <p class="text-body-medium mb-2">
                        {{ tt('Source') }}: {{ store.sourceCount }} · {{ tt('Total') }}: {{ store.counts.total }}
                        ({{ tt('New') }} {{ store.counts.new }} · {{ tt('Merge') }} {{ store.counts.merge }} ·
                        {{ tt('Question') }} {{ store.counts.question }} · {{ tt('Ignore') }} {{ store.counts.ignore }})
                    </p>
                    <v-table density="compact" class="mb-3">
                        <thead>
                            <tr>
                                <th>{{ tt('File') }}</th>
                                <th>{{ tt('Source') }}</th>
                                <th>{{ tt('Range') }}</th>
                                <th>{{ tt('Count') }}</th>
                                <th>{{ tt('Total') }}</th>
                                <th>{{ tt('Status') }}</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="f in store.files" :key="f.fileId">
                                <td>{{ f.name || f.fileId }}</td>
                                <td>{{ kindLabel(f.kind) }}</td>
                                <td>{{ f.range }}</td>
                                <td>{{ f.count }}</td>
                                <td>{{ f.total }}</td>
                                <td>{{ f.status === 'ok' ? tt('Parsed') : (f.error || f.status) }}</td>
                            </tr>
                        </tbody>
                    </v-table>
                    <div v-for="g in groups" :key="g.key" class="mb-3">
                        <div class="font-weight-medium mb-1">{{ tt(g.label) }} ({{ store.counts[g.key] }})</div>
                        <div v-for="e in eventsOf(g.key)" :key="e.eventId" class="d-flex align-center flex-wrap">
                            <v-checkbox density="compact" hide-details
                                        :model-value="selectedIds.includes(e.eventId)"
                                        :label="`${e.description}  ${formatAmount(e.amount)}`"
                                        @update:model-value="toggle(e.eventId)" />
                            <span class="text-caption text-medium-emphasis ms-2" v-if="e.reason">{{ e.reason }}</span>
                        </div>
                    </div>
                </div>
            </template>
        </one-column-dialog-layout>
    </v-dialog>
</template>

<script setup lang="ts">
import { ref } from 'vue';

import type { ReconciliationPreviewEvent } from '@/models/reconciliation.ts';
import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationStore, type ReconciliationSourceFile } from '@/stores/reconciliation.ts';
import { useDesktopPageStore } from '@/stores/desktopPage.ts';

type Kind = 'savings' | 'card' | 'wechat' | 'alipay';

interface PickedFile extends ReconciliationSourceFile {
    fileId: string;
    kind: Kind;
    name: string;
    size: number;
}

const KIND_LABELS: Record<Kind, string> = {
    savings: '招行储蓄卡',
    card: '招行信用卡',
    wechat: '微信支付',
    alipay: '支付宝',
};

const kindOptions = (Object.keys(KIND_LABELS) as Kind[]).map((k) => ({ title: KIND_LABELS[k], value: k }));

const groups = [
    { key: 'new', label: 'New' },
    { key: 'merge', label: 'Merge' },
    { key: 'question', label: 'Question' },
    { key: 'ignore', label: 'Ignore' },
] as const;

const { tt } = useI18n();
const store = useReconciliationStore();
const desktopPageStore = useDesktopPageStore();

const showState = ref<boolean>(false);
const loading = ref<boolean>(false);
const step = ref<'files' | 'preview'>('files');
const pickedFiles = ref<PickedFile[]>([]);
const selectedIds = ref<string[]>([]);
const fileInput = ref<HTMLInputElement | null>(null);
let fileSeq = 0;

let resolveFunc: (() => void) | null = null;
let rejectFunc: ((reason?: unknown) => void) | null = null;

function open(): Promise<void> {
    store.reset();
    step.value = 'files';
    pickedFiles.value = [];
    selectedIds.value = [];
    loading.value = false;
    showState.value = true;

    return new Promise((resolve, reject) => {
        resolveFunc = resolve;
        rejectFunc = reject;
    });
}

function close(completed = false): void {
    if (completed) {
        resolveFunc?.();
    } else {
        rejectFunc?.();
    }

    resolveFunc = null;
    rejectFunc = null;
    showState.value = false;
}

function kindLabel(kind: Kind): string {
    return KIND_LABELS[kind] || kind;
}

function inferKind(name: string): Kind {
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
    return 'savings';
}

function addPickedFiles(items: { name: string, size: number }[]): void {
    for (const it of items) {
        if (pickedFiles.value.some((f) => f.name === it.name)) {
            continue;
        }
        pickedFiles.value.push({
            fileId: `f${++fileSeq}`,
            kind: inferKind(it.name),
            name: it.name,
            size: it.size,
        });
    }
}

function pickFiles(): void {
    fileInput.value?.click();
}

function onFileChange(e: Event): void {
    const input = e.target as HTMLInputElement;

    if (input.files) {
        addPickedFiles(Array.from(input.files).map((f) => ({ name: f.name, size: f.size })));
    }
    input.value = '';
}

function onDrop(e: DragEvent): void {
    if (e.dataTransfer?.files) {
        addPickedFiles(Array.from(e.dataTransfer.files).map((f) => ({ name: f.name, size: f.size })));
    }
}

function loadSamples(): void {
    const ym = new Date().toISOString().slice(0, 7);
    addPickedFiles([
        { name: `招行储蓄卡_${ym}.csv`, size: 1280 },
        { name: `招行信用卡_${ym}.csv`, size: 960 },
        { name: `微信支付_${ym}.csv`, size: 640 },
        { name: `支付宝_${ym}.csv`, size: 512 },
    ]);
}

function removeFile(fileId: string): void {
    pickedFiles.value = pickedFiles.value.filter((f) => f.fileId !== fileId);
}

function eventsOf(group: string): ReconciliationPreviewEvent[] {
    return store.events.filter((e) => e.group === group);
}

function toggle(eventId: string): void {
    const i = selectedIds.value.indexOf(eventId);

    if (i >= 0) {
        selectedIds.value.splice(i, 1);
    } else {
        selectedIds.value.push(eventId);
    }
}

function formatAmount(n: number): string {
    return (n < 0 ? '-' : '+') + (Math.abs(n) / 100).toFixed(2);
}

function formatSize(size: number): string {
    if (size < 1024) {
        return `${size} B`;
    }
    if (size < 1024 * 1024) {
        return `${(size / 1024).toFixed(1)} KB`;
    }
    return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

function analyze(): void {
    loading.value = true;

    store.analyze(pickedFiles.value).then(() => {
        selectedIds.value = store.defaultSelectedIds();
        step.value = 'preview';
        loading.value = false;
    }).catch(error => {
        loading.value = false;

        if (error && !error.processed) {
            desktopPageStore.addErrorToast(error);
        }
    });
}

function submit(): void {
    loading.value = true;
    const requestId = `recon-${Date.now()}`;

    store.commit(selectedIds.value, requestId).then(() => {
        loading.value = false;
        close(true);
    }).catch(error => {
        loading.value = false;

        if (error && !error.processed) {
            desktopPageStore.addErrorToast(error);
        }
    });
}

defineExpose({ open });
</script>

<style scoped>
.drop-zone {
    border: 1px dashed rgba(0, 0, 0, 0.3);
    border-radius: 6px;
    padding: 14px 12px;
}
</style>