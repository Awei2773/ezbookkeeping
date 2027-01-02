<template>
    <div v-if="view && meta">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Statistics Analysis') }}</h1>
                <div class="recon-muted">{{ periodLabel }} · {{ tt('Click a metric to view calculation details') }}</div>
            </div>
        </div>

        <div class="recon-tools">
            <v-btn-toggle v-model="rangeMode" density="compact" variant="outlined" divided :disabled="store.loading">
                <v-btn :value="false">{{ tt('Month') }}</v-btn>
                <v-btn :value="true">{{ tt('Range') }}</v-btn>
            </v-btn-toggle>
            <template v-if="rangeMode">
                <label class="d-flex align-center ga-2">
                    <span class="recon-muted">{{ tt('Start Period') }}</span>
                    <input type="month" class="recon-month-input" v-model="store.statsStartPeriod"
                           :disabled="store.loading" :aria-label="tt('Start Period')" />
                </label>
                <label class="d-flex align-center ga-2">
                    <span class="recon-muted">{{ tt('End Period') }}</span>
                    <input type="month" class="recon-month-input" v-model="store.statsEndPeriod"
                           :disabled="store.loading" :aria-label="tt('End Period')" />
                </label>
                <v-btn color="primary" variant="tonal" :disabled="!canApplyRange || store.loading"
                       @click="applyRange">{{ tt('Apply') }}</v-btn>
                <span v-if="invalidRange" class="recon-red">{{ tt('Invalid date range') }}</span>
            </template>
        </div>

        <v-tabs v-model="store.statsTab" density="compact" class="mb-3">
            <v-tab :value="0">{{ tt('Daily Income And Expense') }}</v-tab>
            <v-tab :value="1">{{ tt('Investment Analysis') }}</v-tab>
            <v-tab :value="2">{{ tt('Asset Analysis') }}</v-tab>
        </v-tabs>

        <v-card v-if="store.statsTab === 0" variant="outlined">
            <v-card-title>{{ tt('Net Expense') }} · {{ formatMoney(stats.dailyTotal) }}</v-card-title>
            <v-card-text>
                <div class="recon-row cursor-pointer" :key="c.category" v-for="c in stats.categories" @click="openDrill(c.category)">
                    <div>
                        <div class="font-weight-medium">{{ c.category }}</div>
                        <div class="recon-muted">{{ tt('Expense Minus Refund') }}</div>
                    </div>
                    <v-btn variant="text">{{ formatMoney(c.amount) }}</v-btn>
                </div>
            </v-card-text>
        </v-card>

        <v-card v-if="store.statsTab === 1" variant="outlined">
            <v-card-title>{{ tt('Investment Analysis') }}</v-card-title>
            <v-card-text>
                <div class="recon-row cursor-pointer" @click="store.investTab = 0; store.go('invest')">
                    <div>
                        <div class="font-weight-medium">{{ tt('Monthly Net Investment') }}</div>
                        <div class="recon-muted">{{ tt('Internal transfer does not count as expense') }}</div>
                    </div>
                    <v-btn variant="text">{{ formatMoney(stats.investmentNet) }}</v-btn>
                </div>
            </v-card-text>
        </v-card>

        <template v-if="store.statsTab === 2">
            <div class="recon-hero">
                <div class="recon-hero-label">{{ assetPeriodLabel }} · {{ assets.complete ? tt('Net Assets') : tt('Calculable Partial Net Amount') }}</div>
                <div style="font-size: 30px; font-weight: 600; margin: 6px 0 12px;">{{ formatMoney(assets.net) }}</div>
                <div class="d-flex flex-wrap ga-4">
                    <div>
                        <div class="recon-hero-label">{{ tt('Cash') }} · {{ assets.cashAccounts.length }}/3 {{ tt('Accounts Matched') }}</div>
                        <div class="recon-amount">{{ assets.cashAccounts.length ? formatMoney(assets.cashTotal) : '—' }}</div>
                    </div>
                    <div>
                        <div class="recon-hero-label">{{ tt('Investment Market Value') }}</div>
                        <div class="recon-amount">{{ formatMoney(assets.investment) }}</div>
                    </div>
                    <div>
                        <div class="recon-hero-label">{{ tt('Less Credit Card Debt') }}</div>
                        <div class="recon-amount">{{ formatMoney(assets.debt) }}</div>
                    </div>
                </div>
            </div>
            <v-btn variant="outlined" class="mt-2" @click="store.go('accounts')">{{ tt('View Account Details') }}</v-btn>
        </template>

        <v-dialog v-model="drillOpen" max-width="480">
            <v-card>
                <v-card-title>{{ drillCategory }} · {{ tt('Expense Minus Refund') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row" v-for="r in drillRows" :key="r.id">
                        <div>
                            <div class="font-weight-medium">{{ formatDay(r.date) }} {{ r.title }}</div>
                            <div class="recon-muted">{{ r.accountName }} · {{ r.source }}</div>
                        </div>
                        <div class="recon-amount">{{ formatSigned(r.amount) }}</div>
                    </div>
                </v-card-text>
            </v-card>
        </v-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import services from '@/lib/services.ts';
import { formatDay, formatMoney, formatSigned, shiftPeriod } from '@/lib/reconciliationWorkspace.ts';
import type { WorkspaceRow } from '@/models/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const view = computed(() => store.view);
const meta = computed(() => store.meta);
const stats = computed(() => view.value?.stats ?? {
    dailyTotal: 0,
    categories: [],
    investmentNet: 0,
    assets: { cashAccounts: [], cashTotal: 0, debt: null, investment: null, net: null, complete: false },
});
const assets = computed(() => stats.value.assets);

const assetPeriodLabel = computed<string>(() => {
    if (store.statsRangeMode) {
        return store.statsEndPeriod;
    }
    return store.meta?.period || '';
});

const rangeMode = computed<boolean>({
    get: () => store.statsRangeMode,
    set: (enabled: boolean) => {
        if (enabled) {
            const base = store.meta?.period || '';
            void store.setStatsRange(store.statsStartPeriod || base, store.statsEndPeriod || base);
        } else {
            void store.setStatsRange('', '');
        }
    },
});

const periodLabel = computed<string>(() => {
    if (store.statsRangeMode) {
        return `${store.statsStartPeriod} ~ ${store.statsEndPeriod}`;
    }
    const metaValue = meta.value;
    if (!metaValue) {
        return '';
    }
    return metaValue.period || `${metaValue.year}-${String(metaValue.month).padStart(2, '0')}`;
});

const invalidRange = computed<boolean>(() => !!store.statsStartPeriod && !!store.statsEndPeriod
    && store.statsStartPeriod > store.statsEndPeriod);

const canApplyRange = computed<boolean>(() => !!store.statsStartPeriod && !!store.statsEndPeriod && !invalidRange.value);

function applyRange(): void {
    if (!canApplyRange.value) {
        return;
    }
    void store.setStatsRange(store.statsStartPeriod, store.statsEndPeriod);
}

const drillOpen = ref<boolean>(false);
const drillCategory = ref<string>('');
const drillRows = ref<WorkspaceRow[]>([]);

async function openDrill(category: string): Promise<void> {
    drillCategory.value = category;
    drillOpen.value = true;
    let rows: WorkspaceRow[] = [];
    if (store.statsRangeMode && store.statsStartPeriod && store.statsEndPeriod) {
        const months: string[] = [];
        let current = store.statsStartPeriod;
        while (current <= store.statsEndPeriod) {
            months.push(current);
            const next = shiftPeriod(current, 1);
            if (next <= current) {
                break;
            }
            current = next;
        }
        const replies = await Promise.all(months.map((month) => services.getReconciliationRows(month)));
        rows = replies.flatMap((reply) => reply.data?.result?.rows ?? []);
    } else {
        rows = view.value?.rows ?? [];
    }
    drillRows.value = rows.filter((r) => r.kind !== '转账' && r.category === category);
}
</script>
