<template>
    <main-page-layout nav-items-class="reconciliation-nav">
        <template #nav-items>
            <li class="nav-link" :key="item.screen" v-for="item in navItems">
                <a class="d-flex align-center cursor-pointer"
                   :class="{ 'active': isActive(item.screen) }"
                   @click="store.go(item.screen)">
                    <v-icon :icon="item.icon" size="20" class="me-3" />
                    <div class="nav-item-title d-flex flex-column text-truncate">
                        <span class="text-truncate">{{ tt(item.label) }}</span>
                    </div>
                    <v-chip class="ms-auto" size="x-small" v-if="item.screen === 'review' && reviewBadge > 0">{{ reviewBadge }}</v-chip>
                </a>
            </li>
        </template>
        <template #content>
            <div class="reconciliation-workspace pa-4">
                <v-alert v-if="store.errorMessage" type="error" variant="tonal" density="compact" closable class="mb-3"
                         @click:close="store.errorMessage = ''">
                    {{ store.errorMessage }}
                </v-alert>
                <v-progress-linear :indeterminate="true" v-if="store.loading" class="mb-3" />

                <template v-if="store.snapshot">
                    <home-panel v-if="store.screen === 'home'" />
                    <transactions-panel v-else-if="store.screen === 'transactions'" />
                    <import-panel v-else-if="store.screen === 'import'" />
                    <preview-panel v-else-if="store.screen === 'preview'" />
                    <result-panel v-else-if="store.screen === 'result'" />
                    <review-panel v-else-if="store.screen === 'review'" />
                    <accounts-panel v-else-if="store.screen === 'accounts'" />
                    <statement-panel v-else-if="store.screen === 'statement'" />
                    <coverage-panel v-else-if="store.screen === 'coverage'" />
                    <stats-panel v-else-if="store.screen === 'stats'" />
                    <batches-panel v-else-if="store.screen === 'batches'" />
                    <invest-panel v-else-if="store.screen === 'invest'" />
                    <settings-panel v-else-if="store.screen === 'settings'" />
                </template>
                <div v-else-if="!store.loading" class="text-center pa-8">
                    <v-btn color="primary" variant="outlined" @click="store.load()">{{ tt('Retry') }}</v-btn>
                </div>
            </div>

        </template>
    </main-page-layout>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue';
import { useRoute } from 'vue-router';

import MainPageLayout from '@/components/desktop/MainPageLayout.vue';

import HomePanel from './panels/HomePanel.vue';
import TransactionsPanel from './panels/TransactionsPanel.vue';
import ImportPanel from './panels/ImportPanel.vue';
import PreviewPanel from './panels/PreviewPanel.vue';
import ResultPanel from './panels/ResultPanel.vue';
import ReviewPanel from './panels/ReviewPanel.vue';
import AccountsPanel from './panels/AccountsPanel.vue';
import StatementPanel from './panels/StatementPanel.vue';
import CoveragePanel from './panels/CoveragePanel.vue';
import StatsPanel from './panels/StatsPanel.vue';
import BatchesPanel from './panels/BatchesPanel.vue';
import InvestPanel from './panels/InvestPanel.vue';
import SettingsPanel from './panels/SettingsPanel.vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import type { WorkspaceScreen } from '@/models/reconciliationWorkspace.ts';

import {
    mdiAlertCircleOutline,
    mdiChartLine,
    mdiChartPie,
    mdiCog,
    mdiCreditCard,
    mdiHistory,
    mdiHome,
    mdiListBox,
    mdiUpload,
} from '@mdi/js';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();
const route = useRoute();

const navItems: { screen: WorkspaceScreen; label: string; icon: string }[] = [
    { screen: 'home', label: 'Ledger Overview', icon: mdiHome },
    { screen: 'transactions', label: 'Transactions', icon: mdiListBox },
    { screen: 'import', label: 'Multi-source Import', icon: mdiUpload },
    { screen: 'review', label: 'Pending Review', icon: mdiAlertCircleOutline },
    { screen: 'accounts', label: 'Accounts', icon: mdiCreditCard },
    { screen: 'stats', label: 'Statistics', icon: mdiChartPie },
    { screen: 'batches', label: 'Import Batches', icon: mdiHistory },
    { screen: 'invest', label: 'Investment', icon: mdiChartLine },
    { screen: 'settings', label: 'Account Binding and Categories', icon: mdiCog },
];

const reviewBadge = computed<number>(() => store.view?.home.todoCount ?? 0);

function isActive(screen: WorkspaceScreen): boolean {
    if (screen === store.screen) {
        return true;
    }
    if (screen === 'accounts' && ['statement', 'coverage'].includes(store.screen)) {
        return true;
    }
    if (screen === 'accounts' && store.screen === 'invest') {
        return false;
    }
    return false;
}

function applyQuery(): void {
    const accountId = route.query['accountId'];
    if (typeof accountId === 'string' && store.meta) {
        const account = store.meta.accounts.find((a) => a.id === accountId);
        if (account) {
            store.accountIndex = account.index;
        }
    }

    const screen = route.query['screen'];
    if (typeof screen === 'string' && SCREENS.includes(screen as WorkspaceScreen)) {
        if (screen === 'statement' && store.accountIndex === 3) {
            store.go('invest');
        } else {
            store.go(screen as WorkspaceScreen);
        }
    }
}

const SCREENS: WorkspaceScreen[] = ['home', 'transactions', 'import', 'preview', 'result', 'review',
    'accounts', 'statement', 'coverage', 'stats', 'batches', 'invest', 'settings'];

onMounted(() => {
    if (!store.snapshot) {
        store.load().then(() => applyQuery());
    } else {
        applyQuery();
    }
});
</script>

<style>
.reconciliation-workspace {
    max-width: 1280px;
    margin: 0 auto;
}

.reconciliation-workspace .recon-title {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
    margin-bottom: 16px;
}

.reconciliation-workspace .recon-title h1 {
    font-size: 24px;
    font-weight: 600;
}

.reconciliation-workspace .recon-hero {
    border-radius: 14px;
    padding: 20px 22px;
    margin: 14px 0;
    background: linear-gradient(118deg, #283347, #344e61);
    color: #fff;
}

.reconciliation-workspace .recon-hero .recon-hero-label {
    color: #d4dee9;
    font-size: 13px;
}

.reconciliation-workspace .recon-metrics {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
    gap: 14px;
    margin: 14px 0;
}

.reconciliation-workspace .recon-metric {
    border: 1px solid #e9e8ee;
    border-radius: 12px;
    padding: 14px 18px;
    background: #fff;
}

.reconciliation-workspace .recon-metric .num {
    font-size: 22px;
    font-weight: 600;
}

.reconciliation-workspace .recon-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 0;
    border-top: 1px solid #e9e8ee;
}

.reconciliation-workspace .recon-row:first-child {
    border-top: 0;
}

.reconciliation-workspace .recon-amount {
    white-space: nowrap;
    font-weight: 600;
}

.reconciliation-workspace .recon-red {
    color: #b74d48;
}

.reconciliation-workspace .recon-green {
    color: #177561;
}

.reconciliation-workspace .recon-orange {
    color: #a9501a;
}

.reconciliation-workspace .recon-muted {
    color: #706f80;
    font-size: 13px;
}

.reconciliation-workspace .recon-track {
    display: flex;
    gap: 2px;
    margin: 6px 0;
}

.reconciliation-workspace .recon-track i {
    flex: 1;
    height: 12px;
    border-radius: 2px;
    background: #b7dfc9;
}

.reconciliation-workspace .recon-track i.miss {
    background: #f0c9a5;
}

.reconciliation-workspace .recon-tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin: 12px 0;
}
</style>
