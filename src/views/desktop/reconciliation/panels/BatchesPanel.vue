<template>
    <div v-if="view">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Import Batches') }}</h1>
                <div class="recon-muted">{{ tt('Undo by event; file evidence remains') }}</div>
            </div>
            <v-spacer />
            <v-btn color="primary" variant="flat" @click="store.go('import')">{{ tt('Multi-source Import') }}</v-btn>
        </div>

        <div v-if="view.batches.length === 0" class="recon-muted">{{ tt('No Import Batches Yet') }}</div>

        <v-card variant="outlined" class="mb-3" :key="b.seq" v-for="b in view.batches">
            <v-card-title>{{ tt('Batch') }} #{{ b.seq }}</v-card-title>
            <v-card-text>
                <div class="recon-row">
                    <div>{{ tt('Success / Failed / Pending') }}</div>
                    <div>{{ b.counts.done }} / {{ b.counts.fail }} / {{ b.counts.wait }}</div>
                </div>
                <div class="recon-row">
                    <div>{{ tt('Undone') }}</div>
                    <div>{{ b.counts.removed }} {{ tt('Items') }}</div>
                </div>
                <div class="recon-row">
                    <div>{{ tt('Files') }}</div>
                    <div class="recon-muted">{{ b.fileNames.join('、') }}</div>
                </div>
                <div class="recon-tools">
                    <v-btn v-if="b.counts.done > 0" size="small" variant="outlined" @click="openUndo(b)">{{ tt('Preview Undo') }}</v-btn>
                    <v-btn v-if="b.counts.wait + b.counts.fail > 0" size="small" variant="outlined" @click="store.reviewTab = 1; store.go('review')">{{ tt('Continue Processing') }}</v-btn>
                    <v-btn v-if="b.counts.removed > 0" size="small" variant="text" @click="openReopen(b)">{{ tt('Reimport') }}</v-btn>
                </div>
            </v-card-text>
        </v-card>

        <!-- 撤销预览 -->
        <v-dialog v-model="undoOpen" max-width="520">
            <v-card v-if="undoPreview">
                <v-card-title>{{ tt('Undo Impact') }} · #{{ undoSeq }}</v-card-title>
                <v-card-text>
                    <div class="recon-row" v-for="e in undoPreview.events" :key="e.eventId">
                        <div>
                            <div class="font-weight-medium">{{ e.name }}</div>
                            <div class="recon-muted" v-if="e.protect">{{ e.protect }}</div>
                        </div>
                        <v-checkbox-btn v-if="!e.protect" :model-value="undoIds.includes(e.eventId)" @update:model-value="toggleUndo(e.eventId)" />
                        <v-btn v-else size="small" variant="text" disabled>{{ tt('Protected') }}</v-btn>
                    </div>
                    <p class="recon-muted mt-2">{{ tt('Refund and original must be undone together; baseline, manual edits and cross-batch references are protected') }}</p>
                    <div class="recon-red" v-if="undoError">{{ undoError }}</div>
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="undoOpen = false">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" :disabled="undoIds.length === 0" @click="confirmUndo">{{ tt('Confirm Undo') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>

        <!-- 重新导入 -->
        <v-dialog v-model="reopenOpen" max-width="420">
            <v-card v-if="reopenBatch">
                <v-card-title>{{ tt('Reimport Undone Events') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row" v-for="e in reopenBatch.removedEvents" :key="e.index">
                        <div>{{ e.name }}</div>
                        <div class="recon-muted">{{ tt('Back To Pending') }}</div>
                    </div>
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="reopenOpen = false">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="confirmReopen">{{ tt('Confirm Reopen') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import type { WorkspaceBatchView, WorkspaceUndoPreview } from '@/models/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const view = computed(() => store.view);

const undoOpen = ref<boolean>(false);
const undoPreview = ref<WorkspaceUndoPreview | null>(null);
const undoSeq = ref<number>(0);
const undoIds = ref<string[]>([]);
const undoError = ref<string>('');

function openUndo(batch: WorkspaceBatchView): void {
    undoSeq.value = batch.seq;
    undoError.value = '';
    undoPreview.value = null;
    store.loadUndoPreview(batch.seq).then((result) => {
        if (!result.ok || !result.preview) {
            store.errorMessage = result.error || '无法预览撤销影响';
            return;
        }
        undoPreview.value = result.preview;
        undoIds.value = result.preview.removable.slice();
        undoOpen.value = true;
    });
}

function toggleUndo(eventId: string): void {
    const i = undoIds.value.indexOf(eventId);
    if (i >= 0) {
        undoIds.value.splice(i, 1);
    } else {
        undoIds.value.push(eventId);
    }
}

function confirmUndo(): void {
    store.undoBatch(undoSeq.value, undoIds.value).then((result) => {
        if (!result.ok) {
            undoError.value = result.error || '操作失败';
            return;
        }
        undoOpen.value = false;
    });
}

const reopenOpen = ref<boolean>(false);
const reopenSeq = ref<number>(0);
const reopenBatch = computed<WorkspaceBatchView | null>(() => view.value?.batches.find((b) => b.seq === reopenSeq.value) ?? null);

function openReopen(batch: WorkspaceBatchView): void {
    reopenSeq.value = batch.seq;
    reopenOpen.value = true;
}

function confirmReopen(): void {
    store.reopenBatch(reopenSeq.value).then((result) => {
        if (!result.ok) {
            store.errorMessage = result.error || '操作失败';
        }
        reopenOpen.value = false;
        store.reviewTab = 1;
        store.go('review');
    });
}
</script>
