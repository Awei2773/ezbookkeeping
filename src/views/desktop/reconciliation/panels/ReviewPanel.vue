<template>
    <div v-if="view">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Pending Review Center') }}</h1>
                <div class="recon-muted">{{ tt('Amount issues and posted uncategorized rows handled separately') }}</div>
            </div>
        </div>

        <v-tabs v-model="store.reviewTab" density="compact" class="mb-3">
            <v-tab :value="0">{{ tt('Amount Differences') }} {{ conflict.pending ? 1 : 0 }}</v-tab>
            <v-tab :value="1">{{ tt('To Process') }} {{ review.todo.length }}</v-tab>
            <v-tab :value="2">{{ tt('Uncategorized') }} {{ review.uncategorized.length }}</v-tab>
        </v-tabs>

        <!-- 金额差异 -->
        <template v-if="store.reviewTab === 0">
            <v-card v-if="conflict.pending" variant="outlined" class="mb-3">
                <v-card-title>{{ conflictDateLabel }} {{ tt('Shanjian Bookstore') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row"><div>{{ tt('Manual Entry') }} · {{ tt('Alipay Balance') }}</div><div class="recon-amount">¥16.00</div></div>
                    <div class="recon-row"><div>{{ tt('Alipay Statement') }}</div><div class="recon-amount">¥18.00</div></div>
                    <v-alert type="warning" variant="tonal" density="compact" class="mt-3 mb-0">
                        <div class="font-weight-medium">{{ tt('Same Merchant, Amount Differs By 2 Yuan') }}</div>
                        <div class="recon-muted">{{ tt('Fixing by statement reduces Alipay balance by 2 and increases expense by 2') }}</div>
                    </v-alert>
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="outlined" @click="confirmType = 'keep'">{{ tt('Keep Original Ledger') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="confirmType = 'fix'">{{ tt('Fix By Statement') }}</v-btn>
                </v-card-actions>
            </v-card>
            <v-alert v-else type="success" variant="tonal" class="mb-3">
                <div class="font-weight-medium mb-1">{{ tt('No Pending Amount Conflicts') }}</div>
                <div class="recon-muted mb-2">{{ decisionText }}</div>
                <v-btn size="small" color="primary" variant="tonal" @click="store.go('transactions')">{{ tt('View Transactions') }}</v-btn>
            </v-alert>

            <v-card variant="outlined">
                <v-card-title>{{ tt('Next Step') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row cursor-pointer" @click="store.accountIndex = 0; store.go('statement')">
                        <div>
                            <div class="font-weight-medium">{{ tt('Account Statement') }}</div>
                            <div class="recon-muted">{{ tt('Check coverage and verify closing balance') }}</div>
                        </div>
                        <v-btn variant="text">{{ tt('Open') }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>
        </template>

        <!-- 待处理 -->
        <v-card v-if="store.reviewTab === 1" variant="outlined">
            <v-card-title class="d-flex align-center">
                <span>{{ tt('Unposted Events') }}</span>
                <v-spacer />
                <v-btn v-if="hasFailed" size="small" variant="text" @click="store.retryAll()">{{ tt('Retry All Failed Items') }}</v-btn>
            </v-card-title>
            <v-card-text>
                <div v-if="review.todo.length === 0" class="recon-muted">{{ tt('No Unfinished Events') }}</div>
                <div class="recon-row" v-for="t in review.todo" :key="t.index">
                    <div>
                        <div class="font-weight-medium">{{ t.name }}</div>
                        <div class="recon-muted" v-if="t.waitingOriginal">{{ tt('Waiting For Original Entry') }}</div>
                        <div class="recon-muted" v-else-if="t.failed">{{ tt('Retry Whole Order') }}</div>
                    </div>
                    <v-btn size="small" variant="outlined" :disabled="!t.canResume" @click="store.resume(t.eventId)">
                        {{ t.waitingOriginal ? tt('Waiting For Original Entry') : (t.failed ? tt('Retry Whole Order') : tt('Confirm Entry')) }}
                    </v-btn>
                </div>
            </v-card-text>
        </v-card>

        <!-- 待分类 -->
        <v-card v-if="store.reviewTab === 2" variant="outlined">
            <v-card-title>{{ tt('Posted, Uncategorized') }}</v-card-title>
            <v-card-text>
                <div v-if="review.uncategorized.length === 0" class="recon-muted">{{ tt('All Categorized') }}</div>
                <div class="recon-row" v-for="r in review.uncategorized" :key="r.id">
                    <div>
                        <div class="font-weight-medium">{{ formatDay(r.date) }} {{ r.title }}</div>
                        <div class="recon-muted">{{ r.accountName }} · {{ r.source }}</div>
                    </div>
                    <v-select density="compact" hide-details variant="outlined" style="max-width: 130px;" :label="tt('Category')"
                              :items="CATEGORIES" :model-value="r.category"
                              @update:model-value="(v) => assignCategory(r.id, v)" />
                </div>
            </v-card-text>
        </v-card>

        <v-dialog :model-value="confirmType !== null" max-width="420" @update:model-value="cancelConfirm">
            <v-card>
                <v-card-title>{{ confirmType === 'fix' ? tt('Fix Existing Transaction') : tt('Keep Original Manual Entry') }}</v-card-title>
                <v-card-text>
                    {{ confirmType === 'fix' ? tt('Change 16 yuan to 18 yuan, no new transaction; fix is protected from undo') : tt('Keep 16 yuan and record the bill difference; balance unchanged') }}
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="confirmType = null">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="doResolve">{{ confirmType === 'fix' ? tt('Confirm Fix') : tt('Confirm Keep') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import { formatDay, formatDaySlash } from '@/lib/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const CATEGORIES = ['日用', '餐饮', '学习', '出行', '待分类'];

const view = computed(() => store.view);
const conflictDateLabel = computed<string>(() => formatDaySlash(store.meta?.month || 1, 8));
const review = computed(() => view.value?.review ?? {
    conflict: { pending: false, decision: '', handAmount: -1600, billAmount: -1800, diff: 200 },
    todo: [], uncategorized: [],
});
const conflict = computed(() => review.value.conflict);
const hasFailed = computed<boolean>(() => review.value.todo.some((t) => t.failed));

const decisionText = computed<string>(() => {
    if (conflict.value.decision === 'fix') {
        return tt('Bookstore expense fixed to 18 yuan');
    }
    if (conflict.value.decision === 'keep') {
        return tt('Kept 16 yuan manual entry, bill difference retained');
    }
    return tt('Transactions with amount or account mismatch appear here');
});

const confirmType = ref<'keep' | 'fix' | null>(null);

function cancelConfirm(): void {
    confirmType.value = null;
}

function doResolve(): void {
    const fix = confirmType.value === 'fix';
    confirmType.value = null;
    store.resolveConflict(fix).then((result) => {
        if (!result.ok) {
            store.errorMessage = result.error || '操作失败';
        }
    });
}

function assignCategory(rowId: string, category: string): void {
    store.editCategory([rowId], category).then((result) => {
        if (!result.ok) {
            store.errorMessage = result.error || '操作失败';
        }
    });
}
</script>
