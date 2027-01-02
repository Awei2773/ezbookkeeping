<template>
    <div v-if="view && meta">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Statement Coverage') }}</h1>
                <div class="recon-muted">{{ meta.month }} {{ tt('Month') }} · {{ tt('Green Covered, Orange Uncovered') }}</div>
            </div>
            <period-selector />
            <v-spacer />
            <v-btn variant="text" @click="store.go('accounts')">{{ tt('Back To Accounts') }}</v-btn>
        </div>

        <v-alert type="info" variant="tonal" class="mb-3">
            {{ tt('Check day by day by declared statement dates; a fully covered zero-transaction day still counts as covered') }}
        </v-alert>

        <v-card variant="outlined" class="mb-3" :key="c.accountIndex" v-for="c in view.coverage">
            <v-card-title>{{ c.name }}</v-card-title>
            <v-card-text>
                <coverage-track :gaps="c.gaps" :month="meta.month" :day-count="daysInMonth(meta.year, meta.month)" show-labels />
                <div class="recon-muted mt-2" v-if="c.gaps.length > 0">{{ tt('Uncovered') }} {{ formatGapText(meta.month, c.gaps) }}</div>
                <div class="recon-muted mt-2" v-else>{{ tt('Full Month Covered') }}</div>
                <div class="recon-row" v-for="name in c.fileNames" :key="name">
                    <div>{{ name }}</div>
                </div>
                <div class="recon-tools">
                    <v-btn size="small" variant="outlined" @click="store.accountIndex = c.accountIndex; store.go('statement')">{{ tt('View Statement') }}</v-btn>
                    <v-btn size="small" color="primary" variant="tonal" v-if="c.gaps.length > 0" @click="supplement(c.accountIndex)">{{ tt('Supplement Statements') }}</v-btn>
                </div>
            </v-card-text>
        </v-card>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import { daysInMonth, formatGapText } from '@/lib/reconciliationWorkspace.ts';
import CoverageTrack from '../CoverageTrack.vue';
import PeriodSelector from '../PeriodSelector.vue';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const view = computed(() => store.view);
const meta = computed(() => store.meta);

function supplement(accountIndex: number): void {
    const account = meta.value?.accounts.find((a) => a.index === accountIndex);
    if (account) {
        store.importAccountIds = [account.id];
    }
    store.go('import');
}
</script>
