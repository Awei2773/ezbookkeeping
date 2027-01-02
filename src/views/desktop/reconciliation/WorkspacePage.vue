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
            <div class="reconciliation-workspace"
                 :class="{
                     'reconciliation-workspace--review': store.screen === 'review',
                     'reconciliation-workspace--review-pending': store.screen === 'review' && store.reviewTab === 1,
                     'pa-4': store.screen !== 'review'
                 }">
                <v-alert v-if="store.errorMessage" type="error" variant="tonal" density="compact" closable class="mb-3"
                         @click:close="store.errorMessage = ''">
                    {{ store.errorMessage }}
                </v-alert>
                <v-progress-linear :indeterminate="true" v-if="store.loading" class="mb-3" />

                <div v-if="showPeriodBar" class="recon-period-bar">
                    <v-btn :icon="mdiChevronLeft" variant="outlined" size="small" density="comfortable"
                           :aria-label="tt('Previous Period')" :disabled="store.loading" @click="store.shiftCurrentPeriod(-1)" />
                    <input type="month" class="recon-month-input" :value="currentPeriodValue" :disabled="store.loading"
                           @change="onPeriodChange" />
                    <v-btn :icon="mdiChevronRight" variant="outlined" size="small" density="comfortable"
                           :aria-label="tt('Next Period')" :disabled="store.loading" @click="store.shiftCurrentPeriod(1)" />
                    <v-btn variant="text" size="small" :disabled="store.loading" @click="store.resetPeriod()">{{ tt('This Month') }}</v-btn>
                </div>

                <template v-if="store.snapshot">
                    <home-panel v-if="store.screen === 'home'" />
                    <transactions-panel v-else-if="store.screen === 'transactions'" />
                    <import-panel v-else-if="store.screen === 'import'" />
                    <analysis-panel v-else-if="store.screen === 'preview'" />
                    <entry-panel v-else-if="store.screen === 'entry'" />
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
    <teleport to="body">
        <div v-if="dragActive" class="recon-drag-overlay" role="status" aria-live="polite">
            <div class="recon-drag-frame">
                <div class="recon-drag-icon">
                    <svg width="58" height="58" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="1.6"
                         stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                        <path d="M12 16V4" />
                        <path d="M7.5 8.5 12 4l4.5 4.5" />
                        <path d="M4 15.5v2.2A2.3 2.3 0 0 0 6.3 20h11.4a2.3 2.3 0 0 0 2.3-2.3v-2.2" />
                    </svg>
                </div>
                <div class="recon-drag-title">{{ tt('Release To Upload And Parse Files') }}</div>
                <div class="recon-drag-desc">{{ tt('Drop Files Anywhere To Upload') }}</div>
                <div class="recon-drag-chips">
                    <span class="recon-drag-chip">{{ tt('Automatic Upload') }}</span>
                    <span class="recon-drag-chip">{{ tt('Automatic Parse') }}</span>
                    <span class="recon-drag-chip">{{ tt('Open Preview After Parsing') }}</span>
                </div>
                <div class="recon-drag-hint">{{ tt('Upload Parse And Preview Start On Release') }}</div>
            </div>
        </div>
    </teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRoute } from 'vue-router';

import MainPageLayout from '@/components/desktop/MainPageLayout.vue';

import HomePanel from './panels/HomePanel.vue';
import TransactionsPanel from './panels/TransactionsPanel.vue';
import ImportPanel from './panels/ImportPanel.vue';
import AnalysisPanel from './panels/AnalysisPanel.vue';
import EntryPanel from './panels/EntryPanel.vue';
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
    mdiChevronLeft,
    mdiChevronRight,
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

const dragActive = ref<boolean>(false);
let dragDepth = 0;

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

const currentPeriodValue = computed<string>(() => store.meta?.period ?? '');
const showPeriodBar = computed<boolean>(() => !!store.snapshot && !!store.meta
    && !['import', 'preview', 'entry', 'result', 'review', 'statement', 'coverage'].includes(store.screen));

function onPeriodChange(event: Event): void {
    const input = event.target as HTMLInputElement;
    if (input.value) {
        store.setPeriod(input.value).catch(() => {});
    }
}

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
    if (screen === 'import' && ['preview', 'entry'].includes(store.screen)) {
        return true;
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

const SCREENS: WorkspaceScreen[] = ['home', 'transactions', 'import', 'preview', 'entry', 'result', 'review',
    'accounts', 'statement', 'coverage', 'stats', 'batches', 'invest', 'settings'];

function isFileDrag(event: DragEvent): boolean {
    return Array.from(event.dataTransfer?.types ?? []).includes('Files');
}

function handleWindowDragEnter(event: DragEvent): void {
    if (!isFileDrag(event)) {
        return;
    }
    event.preventDefault();
    if (store.importLoading) {
        return;
    }
    dragDepth += 1;
    dragActive.value = true;
}

function handleWindowDragOver(event: DragEvent): void {
    if (!isFileDrag(event)) {
        return;
    }
    event.preventDefault();
    if (event.dataTransfer) {
        event.dataTransfer.dropEffect = store.importLoading ? 'none' : 'copy';
    }
}

function handleWindowDragLeave(): void {
    if (dragDepth === 0) {
        return;
    }
    dragDepth = Math.max(0, dragDepth - 1);
    if (dragDepth === 0) {
        dragActive.value = false;
    }
}

function handleWindowDrop(event: DragEvent): void {
    if (!isFileDrag(event)) {
        return;
    }
    event.preventDefault();
    dragDepth = 0;
    dragActive.value = false;
    if (store.importLoading) {
        return;
    }
    const files = event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : [];
    if (files.length === 0) {
        return;
    }
    store.go('import');
    store.addImportFiles(files);
    void store.analyzeImport();
}

function handleWindowKeyDown(event: KeyboardEvent): void {
    if (event.key === 'Escape' && dragActive.value) {
        dragDepth = 0;
        dragActive.value = false;
    }
}

onMounted(() => {
    window.addEventListener('dragenter', handleWindowDragEnter);
    window.addEventListener('dragover', handleWindowDragOver);
    window.addEventListener('dragleave', handleWindowDragLeave);
    window.addEventListener('drop', handleWindowDrop);
    window.addEventListener('keydown', handleWindowKeyDown);
    if (!store.snapshot) {
        store.load().then(() => applyQuery());
    } else {
        applyQuery();
    }
});

onBeforeUnmount(() => {
    window.removeEventListener('dragenter', handleWindowDragEnter);
    window.removeEventListener('dragover', handleWindowDragOver);
    window.removeEventListener('dragleave', handleWindowDragLeave);
    window.removeEventListener('drop', handleWindowDrop);
    window.removeEventListener('keydown', handleWindowKeyDown);
});
</script>

<style>
.reconciliation-workspace {
    max-width: 1280px;
    margin: 0 auto;
}

.reconciliation-workspace.reconciliation-workspace--review {
    max-width: none;
    margin: 0;
    padding: 22px 32px 18px;
}

.reconciliation-workspace.reconciliation-workspace--review-pending {
    height: calc(100vh - var(--ebk-navbar-height) - var(--ebk-page-gutter) - var(--ebk-page-gutter) - 1px);
    overflow: hidden;
    display: flex;
    flex-direction: column;
    box-sizing: border-box;
}

.reconciliation-workspace .recon-title {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
    margin-bottom: 16px;
}

.reconciliation-workspace .recon-period-bar {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 16px;
}

.reconciliation-workspace .recon-month-input {
    width: 150px;
    padding: 5px 8px;
    border: 1px solid #c9c8d4;
    border-radius: 6px;
    background: #fff;
    color: #283347;
    font-size: 14px;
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

.recon-drag-overlay {
    position: fixed;
    inset: 0;
    z-index: 3000;
    display: flex;
    align-items: center;
    justify-content: center;
    box-sizing: border-box;
    padding: 28px;
    background: rgba(20, 27, 40, 0.62);
    backdrop-filter: blur(3px);
    pointer-events: none;
}

.recon-drag-frame {
    position: relative;
    width: 100%;
    height: 100%;
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    border: 2px dashed rgba(255, 255, 255, 0.88);
    border-radius: 28px;
    background: radial-gradient(circle at 50% 42%, rgba(198, 126, 72, 0.22), rgba(198, 126, 72, 0.05) 42%, rgba(255, 255, 255, 0.02) 70%);
    box-shadow: inset 0 0 80px rgba(198, 126, 72, 0.10);
    color: #fff;
}

.recon-drag-icon {
    width: 112px;
    height: 112px;
    display: flex;
    align-items: center;
    justify-content: center;
    margin-bottom: 28px;
    border-radius: 50%;
    background: linear-gradient(145deg, #d69660, #b96c36);
    box-shadow: 0 18px 45px rgba(0, 0, 0, 0.28), 0 0 0 10px rgba(255, 255, 255, 0.06);
}

.recon-drag-title {
    margin-bottom: 14px;
    font-size: 34px;
    line-height: 1.25;
    font-weight: 700;
    letter-spacing: 0.5px;
    text-shadow: 0 2px 10px rgba(0, 0, 0, 0.25);
}

.recon-drag-desc {
    margin-bottom: 30px;
    color: rgba(255, 255, 255, 0.86);
    font-size: 17px;
}

.recon-drag-chips {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 12px;
}

.recon-drag-chip {
    display: inline-flex;
    align-items: center;
    padding: 9px 18px;
    border: 1px solid rgba(255, 255, 255, 0.22);
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.12);
    color: rgba(255, 255, 255, 0.94);
    font-size: 14px;
    backdrop-filter: blur(4px);
}

.recon-drag-hint {
    position: absolute;
    bottom: 44px;
    color: rgba(255, 255, 255, 0.55);
    font-size: 13px;
}
</style>
