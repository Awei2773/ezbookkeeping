<template>
    <div v-if="meta">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Multi-source Import') }}</h1>
                <div class="recon-muted">{{ tt('Select Accounts And Files') }}</div>
            </div>
            <v-spacer />
            <v-btn variant="text" @click="store.go('coverage')">{{ tt('View Coverage') }}</v-btn>
        </div>

        <v-card variant="outlined" class="mb-3">
            <v-card-title>{{ tt('Import Scope') }}</v-card-title>
            <v-card-text>
                <v-select v-model="store.importAccountIds" :items="accountOptions" multiple density="compact"
                          hide-details variant="outlined" style="min-width: 260px; max-width: 480px;"
                          :label="tt('Accounts')" />
                <div class="text-caption text-medium-emphasis mt-2">
                    {{ tt('Import Period Is Confirmed In Preview') }}
                </div>
            </v-card-text>
        </v-card>

        <v-card variant="outlined" class="mb-3">
            <v-card-title>{{ tt('Files') }} · {{ store.importFiles.length }}</v-card-title>
            <v-card-text>
                <div class="drop-zone mb-3 text-center text-body-2 text-medium-emphasis"
                     :class="{ 'drop-zone-disabled': store.importLoading }"
                     role="button" tabindex="0" :aria-label="tt('Drag Files Here')"
                     @click="pickFiles" @keydown.enter.prevent="pickFiles" @keydown.space.prevent="pickFiles"
                     @dragover.prevent @drop.prevent="onDrop">
                    {{ tt('Drag Files Here') }}
                </div>

                <v-table v-if="store.importFiles.length > 0" density="compact">
                    <thead>
                        <tr>
                            <th>{{ tt('File') }}</th>
                            <th>{{ tt('Size') }}</th>
                            <th>{{ tt('Source Type') }}</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="f in store.importFiles" :key="f.fileId">
                            <td>
                                {{ f.name }}
                                <div v-if="f.state === 'uploading'" class="text-caption text-medium-emphasis">{{ tt('Uploading') }}</div>
                                <div v-else-if="f.state === 'error'" class="text-caption text-error">{{ f.error }}</div>
                            </td>
                            <td>{{ formatSize(f.size) }}</td>
                            <td style="max-width: 180px;">
                                <v-select :model-value="f.kind" :items="kindOptions" density="compact"
                                          hide-details variant="outlined"
                                          @update:model-value="(kind) => store.setImportFileKind(f.fileId, kind)" />
                            </td>
                            <td>
                                <v-btn variant="text" size="small" color="error" :disabled="store.importLoading"
                                       @click="store.removeImportFile(f.fileId)">
                                    {{ tt('Remove') }}
                                </v-btn>
                            </td>
                        </tr>
                    </tbody>
                </v-table>

                <div v-if="store.importFiles.length > 0" class="mt-2">
                    <v-btn variant="text" size="small" :disabled="store.importLoading" @click="clearFiles">
                        {{ tt('Clear') }}
                    </v-btn>
                </div>

                <input ref="fileInput" type="file" multiple class="d-none" @change="onFileChange" />
            </v-card-text>
        </v-card>

        <v-alert v-if="store.importError" type="error" variant="tonal" density="compact" class="mb-3">
            {{ store.importError }}
        </v-alert>

        <v-progress-linear v-if="store.importLoading" indeterminate class="mb-3" />

        <div class="recon-tools">
            <v-btn variant="outlined" :disabled="store.importLoading" @click="store.go('transactions')">
                {{ tt('Back To Transactions') }}
            </v-btn>
            <v-btn color="primary" variant="flat" :disabled="store.importFiles.length === 0" :loading="store.importLoading"
                    @click="analyze">
                {{ tt('Parse Files') }}
            </v-btn>
        </div>
    </div>
</template>

<script setup lang="ts">
import { computed, useTemplateRef } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import type { ReconciliationSourceKind } from '@/models/reconciliation.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();
const fileInput = useTemplateRef<HTMLInputElement>('fileInput');

const meta = computed(() => store.meta);

const KIND_LABELS: Record<ReconciliationSourceKind, string> = {
    savings: '招行储蓄卡',
    card: '招行信用卡',
    wechat: '微信支付',
    alipay: '支付宝',
};
const kindOptions = (Object.keys(KIND_LABELS) as ReconciliationSourceKind[])
    .map((kind) => ({ title: KIND_LABELS[kind], value: kind }));

const accountOptions = computed(() => (meta.value?.accounts ?? []).map((a) => ({ title: a.name, value: a.id })));

function pickFiles(): void {
    if (store.importLoading) {
        return;
    }
    fileInput.value?.click();
}

function onFileChange(event: Event): void {
    const input = event.target as HTMLInputElement;
    const files = input.files ? Array.from(input.files) : [];
    if (files.length > 0) {
        store.addImportFiles(files);
    }
    input.value = '';
}

function onDrop(event: DragEvent): void {
    if (event.dataTransfer?.files) {
        store.addImportFiles(Array.from(event.dataTransfer.files));
    }
}

function clearFiles(): void {
    store.clearImportFlow();
}

function analyze(): void {
    store.analyzeImport().then((result) => {
        if (!result.ok && result.error) {
            store.importError = result.error;
        }
    });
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
</script>

<style scoped>
.drop-zone {
    border: 1px dashed rgba(0, 0, 0, 0.3);
    border-radius: 6px;
    padding: 14px 12px;
    cursor: pointer;
    transition: border-color 0.15s, background-color 0.15s;
}

.drop-zone:hover,
.drop-zone:focus-visible {
    border-color: rgb(var(--v-theme-primary));
    background-color: rgba(var(--v-theme-primary), 0.04);
    outline: none;
}

.drop-zone-disabled {
    pointer-events: none;
    opacity: 0.6;
}
</style>
