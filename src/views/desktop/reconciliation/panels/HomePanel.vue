<template>
    <div v-if="view">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Ledger Overview') }}</h1>
                <div class="recon-muted">{{ store.meta?.period || '' }}</div>
            </div>
            <v-spacer />
            <v-btn color="primary" variant="flat" @click="store.go('import')">{{ tt('Multi-source Import') }}</v-btn>
        </div>

        <v-alert v-if="view.batches.length === 0" type="info" variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ tt('No Imported Files') }}</div>
            <div class="recon-muted mb-2">{{ tt('Import Statements To Start') }}</div>
            <v-btn size="small" color="primary" variant="tonal" @click="store.go('import')">{{ tt('Multi-source Import') }}</v-btn>
        </v-alert>

        <v-alert v-if="view.home.todoCount > 0" type="warning" variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ view.home.todoCount }} {{ tt('Pending Items') }}</div>
            <div class="recon-muted mb-2">{{ tt('Amount differences, unselected items and failures can be handled separately') }}</div>
            <v-btn size="small" color="primary" variant="tonal" @click="goReview">{{ tt('Open Pending Review') }}</v-btn>
        </v-alert>

        <div class="recon-hero">
            <div class="recon-hero-label">{{ tt('As of Period End') }} · {{ assets.complete ? tt('Net Assets') : tt('Calculable Partial Net Amount') }}</div>
            <div style="font-size: 30px; font-weight: 600; margin: 6px 0 12px;">{{ formatMoney(assets.net) }}</div>
            <div class="d-flex flex-wrap ga-4">
                <div>
                    <div class="recon-hero-label">{{ tt('Cash') }} · {{ assets.cashAccounts.length }}/3 {{ tt('Accounts Matched') }}</div>
                    <div class="recon-amount">{{ assets.cashAccounts.length ? formatMoney(assets.cashTotal) : '—' }}</div>
                </div>
                <div>
                    <div class="recon-hero-label">{{ tt('Investment Market Value') }} · {{ valuedCount }}/{{ view.invest.products.length }}</div>
                    <div class="recon-amount">{{ formatMoney(assets.investment) }}</div>
                </div>
                <div>
                    <div class="recon-hero-label">{{ tt('Less Credit Card Debt') }}</div>
                    <div class="recon-amount">{{ formatMoney(assets.debt) }}</div>
                </div>
            </div>
            <div class="recon-hero-label mt-3">{{ tt('Only confirmed book values and recorded market values are included') }}</div>
        </div>

        <v-card class="mt-4" variant="outlined">
            <v-card-title>{{ tt('Common Actions') }}</v-card-title>
            <v-card-text>
                <div class="recon-row cursor-pointer" @click="store.go('accounts')">
                    <div>
                        <div class="font-weight-medium">{{ tt('Check Accounts') }}</div>
                        <div class="recon-muted">{{ tt('Coverage calendar, closing voucher and opening history') }}</div>
                    </div>
                    <v-btn variant="text">{{ tt('Open') }}</v-btn>
                </div>
                <div class="recon-row cursor-pointer" @click="store.go('invest')">
                    <div>
                        <div class="font-weight-medium">{{ tt('Investment Management') }}</div>
                        <div class="recon-muted">{{ tt('Batch valuation, plans and supplementary allocation') }}</div>
                    </div>
                    <v-btn variant="text">{{ tt('Open') }}</v-btn>
                </div>
                <div class="recon-row cursor-pointer" @click="store.go('settings')">
                    <div>
                        <div class="font-weight-medium">{{ tt('Account Binding and Categories') }}</div>
                        <div class="recon-muted">{{ tt('Account binding and category rules') }}</div>
                    </div>
                    <v-btn variant="text">{{ tt('Open') }}</v-btn>
                </div>
            </v-card-text>
        </v-card>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import { formatMoney } from '@/lib/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const view = computed(() => store.view);
const assets = computed(() => view.value?.home.assets ?? { cashAccounts: [], cashTotal: 0, debt: null, investment: null, net: null, complete: false });
const valuedCount = computed(() => view.value?.invest.values.filter((v) => v != null).length ?? 0);

function goReview(): void {
    store.reviewTab = view.value?.review.conflict.pending ? 0 : (view.value?.review.todo.length ? 1 : 2);
    store.go('review');
}
</script>
