<template>
    <div v-if="batch && view">
        <div class="recon-title">
            <div>
                <h1>{{ batch.counts.fail > 0 ? tt('Partially Succeeded') : tt('Selected Transactions Processed') }}</h1>
                <div class="recon-muted">{{ tt('Step 3') }} · {{ tt('Batch') }} #{{ batch.seq }}</div>
            </div>
        </div>

        <v-alert type="success" variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ tt('Ledger Updated') }}</div>
            <div class="recon-muted mb-2">{{ tt('New') }} {{ batch.newRows }} {{ tt('Rows') }}，{{ tt('Evidence Added') }} {{ batch.mergeCount }} {{ tt('Rows') }}。{{ tt('View source in transaction details') }}</div>
            <v-btn size="small" color="primary" variant="tonal" @click="store.go('transactions')">{{ tt('View Posted Entries') }}</v-btn>
        </v-alert>

        <v-alert v-if="view.home.todoCount > 0" type="warning" variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ tt('Still Have Pending Events') }}</div>
            <div class="recon-muted mb-2">{{ tt('Unselected or failed transactions were not posted') }}</div>
            <v-btn size="small" color="primary" variant="tonal" @click="store.reviewTab = 1; store.go('review')">{{ tt('View Pending Items') }}</v-btn>
        </v-alert>

        <v-card variant="outlined">
            <v-card-title>{{ tt('Next Steps') }}</v-card-title>
            <v-card-text>
                <div class="recon-row cursor-pointer" v-if="view.pending" @click="store.reviewTab = 0; store.go('review')">
                    <div>
                        <div class="font-weight-medium">{{ tt('Review Bookstore Expense') }}</div>
                        <div class="recon-muted">{{ tt('Keep original ledger, waiting for your decision') }}</div>
                    </div>
                    <v-btn variant="text">{{ tt('Difference') }} ¥2</v-btn>
                </div>
                <div class="recon-row cursor-pointer" @click="store.accountIndex = 0; store.go('statement')">
                    <div>
                        <div class="font-weight-medium">{{ tt('Check CMB Savings Account') }}</div>
                        <div class="recon-muted">{{ savingsGaps ? tt('Still Have Uncovered Dates') : tt('Can Enter Closing Voucher') }}</div>
                    </div>
                    <v-btn variant="text">{{ tt('Statement') }}</v-btn>
                </div>
                <div class="recon-row cursor-pointer" @click="store.go('batches')">
                    <div>
                        <div class="font-weight-medium">{{ tt('View Import History') }}</div>
                        <div class="recon-muted">{{ tt('Check Undo Impact') }}</div>
                    </div>
                    <v-btn variant="text">#{{ batch.seq }}</v-btn>
                </div>
            </v-card-text>
        </v-card>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const view = computed(() => store.view);
const batch = computed(() => view.value?.batches[0] ?? null);
const savingsGaps = computed<boolean>(() => (store.view?.coverage.find((c) => c.accountIndex === 0)?.gaps.length ?? 0) > 0);
</script>
