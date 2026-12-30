<template>
    <f7-page ptr @ptr:refresh="reload" @page:afterin="onPageAfterIn">
        <f7-navbar>
            <f7-nav-left back-link></f7-nav-left>
            <f7-nav-title>{{ tt('Reconciliation Workspace') }}</f7-nav-title>
            <f7-nav-right>
                <f7-link icon-f7="arrow_clockwise" :aria-label="tt('Retry')" :class="{ 'disabled': store.loading }" @click="reload"></f7-link>
            </f7-nav-right>
        </f7-navbar>

        <f7-block v-if="store.loading" class="text-align-center">
            <f7-preloader />
        </f7-block>
        <f7-block strong inset class="color-red" v-if="store.errorMessage">
            <div>{{ store.errorMessage }}</div>
            <f7-button @click="reload">{{ tt('Retry') }}</f7-button>
        </f7-block>

        <template v-if="store.view && store.meta && !store.loading">
            <f7-block class="subnav-segmented-bar no-margin-top">
                <f7-segmented strong round>
                    <f7-button :active="tab === 'overview'" @click="tab = 'overview'">{{ tt('Overview') }}</f7-button>
                    <f7-button :active="tab === 'transactions'" @click="tab = 'transactions'">{{ tt('Transactions') }}</f7-button>
                    <f7-button :active="tab === 'review'" @click="tab = 'review'">{{ tt('Pending Review') }}</f7-button>
                    <f7-button :active="tab === 'accounts'" @click="tab = 'accounts'">{{ tt('Accounts') }}</f7-button>
                </f7-segmented>
            </f7-block>

            <!-- 概览 -->
            <template v-if="tab === 'overview'">
                <f7-card class="recon-hero-card">
                    <f7-card-content>
                        <div class="recon-hint">{{ tt('As of Period End') }} · {{ store.meta.period }}</div>
                        <div class="recon-hero-value">{{ formatMoney(assets.net) }}</div>
                        <div class="recon-hero-grid">
                            <div>
                                <div class="recon-hint">{{ tt('Cash') }}</div>
                                <div class="recon-mini-value">{{ formatMoney(assets.cashTotal) }}</div>
                            </div>
                            <div>
                                <div class="recon-hint">{{ tt('Investment Market Value') }}</div>
                                <div class="recon-mini-value">{{ formatMoney(assets.investment) }}</div>
                            </div>
                            <div>
                                <div class="recon-hint">{{ tt('Less Credit Card Debt') }}</div>
                                <div class="recon-mini-value">{{ formatMoney(assets.debt) }}</div>
                            </div>
                        </div>
                        <div class="recon-hint margin-top-half">{{ assets.complete ? tt('Net Assets') : tt('Calculable Partial Net Amount') }}</div>
                    </f7-card-content>
                </f7-card>

                <f7-block strong inset v-if="store.view.batches.length === 0">
                    <div class="font-weight-medium">{{ tt('No Imported Files') }}</div>
                    <div class="recon-hint">{{ tt('Import Statements To Start') }}</div>
                    <div class="recon-hint">{{ tt('Import Files On Desktop') }}</div>
                </f7-block>

                <f7-list strong inset dividers class="margin-top-half">
                    <f7-list-item link="#" :title="`${todoCount} ${tt('Pending Items')}`" @click="tab = 'review'">
                        <template #after><span class="recon-hint">{{ tt('Pending Review') }}</span></template>
                    </f7-list-item>
                    <f7-list-item link="#" :title="tt('Accounts')" @click="tab = 'accounts'"></f7-list-item>
                    <f7-list-item link="#" :title="tt('Transactions')" @click="tab = 'transactions'"></f7-list-item>
                </f7-list>
            </template>

            <!-- 交易 -->
            <template v-if="tab === 'transactions'">
                <f7-list strong inset dividers v-if="sortedRows.length > 0">
                    <f7-list-item v-for="r in sortedRows" :key="r.id" :title="r.title"
                                  :subtitle="`${formatDay(r.date)} · ${r.accountName} · ${r.category}`"
                                  :text="r.source">
                        <template #after>
                            <span :class="r.amount > 0 ? 'recon-positive' : 'recon-negative'">{{ formatSigned(r.amount) }}</span>
                        </template>
                    </f7-list-item>
                </f7-list>
                <f7-block strong inset v-else>
                    {{ tt('No transaction data') }}
                </f7-block>
            </template>

            <!-- 待核 -->
            <template v-if="tab === 'review'">
                <f7-block class="subnav-segmented-bar no-margin-top">
                    <f7-segmented strong round>
                        <f7-button :active="reviewTab === 0" @click="reviewTab = 0">
                            {{ tt('Amount Differences') }} ({{ review.conflict.pending ? 1 : 0 }})
                        </f7-button>
                        <f7-button :active="reviewTab === 1" @click="reviewTab = 1">
                            {{ tt('To Process') }} ({{ review.todo.length }})
                        </f7-button>
                        <f7-button :active="reviewTab === 2" @click="reviewTab = 2">
                            {{ tt('Uncategorized') }} ({{ review.uncategorized.length }})
                        </f7-button>
                    </f7-segmented>
                </f7-block>

                <template v-if="reviewTab === 0">
                    <f7-card v-if="review.conflict.pending">
                        <f7-card-content>
                            <div class="recon-section-title">{{ tt('Amount Differences') }}</div>
                            <div class="recon-row">
                                <span>{{ tt('Manual Entry') }}</span>
                                <span>{{ formatMoney(review.conflict.handAmount) }}</span>
                            </div>
                            <div class="recon-row">
                                <span>{{ tt('Statement') }}</span>
                                <span>{{ formatMoney(review.conflict.billAmount) }}</span>
                            </div>
                            <div class="recon-hint margin-top-half">{{ tt('Difference') }} {{ formatMoney(review.conflict.diff) }}</div>
                            <div class="recon-actions">
                                <f7-button outline round :class="{ 'disabled': store.loading }"
                                           @click="resolveConflict(false)">{{ tt('Keep Original Ledger') }}</f7-button>
                                <f7-button fill round :class="{ 'disabled': store.loading }"
                                           @click="resolveConflict(true)">{{ tt('Fix By Statement') }}</f7-button>
                            </div>
                        </f7-card-content>
                    </f7-card>
                    <f7-block strong inset v-else>
                        <div class="font-weight-medium">{{ tt('No Pending Amount Conflicts') }}</div>
                        <div class="recon-hint" v-if="review.conflict.decision">
                            {{ review.conflict.decision === 'fix' ? tt('Fix By Statement') : tt('Keep Original Ledger') }}
                        </div>
                    </f7-block>
                </template>

                <template v-if="reviewTab === 1">
                    <f7-list strong inset dividers v-if="review.todo.length > 0">
                        <f7-list-item v-for="t in review.todo" :key="t.eventId" :title="t.name"
                                      :subtitle="t.waitingOriginal ? tt('Waiting For Original Entry') : (t.failed ? tt('Retry Whole Order') : '')">
                            <template #after>
                                <f7-button small round :disabled="!t.canResume || store.loading"
                                           @click="resume(t)">{{ t.waitingOriginal ? tt('Waiting For Original Entry') : (t.failed ? tt('Retry Whole Order') : tt('Confirm Entry')) }}</f7-button>
                            </template>
                        </f7-list-item>
                    </f7-list>
                    <f7-block strong inset v-else>{{ tt('No Unfinished Events') }}</f7-block>
                    <f7-block v-if="hasFailed">
                        <f7-button fill round :class="{ 'disabled': store.loading }" @click="retryAll">{{ tt('Retry All Failed Items') }}</f7-button>
                    </f7-block>
                </template>

                <template v-if="reviewTab === 2">
                    <f7-list strong inset dividers v-if="review.uncategorized.length > 0">
                        <f7-list-item v-for="r in review.uncategorized" :key="r.id" link="#"
                                      :title="r.title" :subtitle="`${formatDay(r.date)} · ${r.accountName} · ${r.source}`"
                                      :after="r.category" @click="openCategory(r)"></f7-list-item>
                    </f7-list>
                    <f7-block strong inset v-else>{{ tt('All Categorized') }}</f7-block>
                </template>
            </template>

            <!-- 账户 -->
            <template v-if="tab === 'accounts'">
                <f7-list strong inset dividers>
                    <f7-list-item v-for="a in accounts" :key="a.id" :title="a.name"
                                  :after="formatMoney(a.current)"
                                  :subtitle="tt(ACCOUNT_STATUS_TEXT_KEY[a.statusKey])"
                                  :link="`/reconciliation/statement?accountId=${a.id}`"></f7-list-item>
                </f7-list>
            </template>
        </template>

        <!-- 分类选择 -->
        <f7-popup push swipe-to-close :opened="categoryOpen" @popup:closed="categoryOpen = false">
            <f7-page>
                <f7-navbar>
                    <div class="swipe-handler"></div>
                    <f7-nav-title>{{ tt('Category') }}</f7-nav-title>
                </f7-navbar>
                <f7-list strong inset dividers>
                    <f7-list-item v-for="c in categories" :key="c" link="#" :title="c"
                                  :after="categoryRow?.category === c ? tt('Selected') : ''"
                                  @click="chooseCategory(c)"></f7-list-item>
                </f7-list>
            </f7-page>
        </f7-popup>
    </f7-page>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Router } from 'framework7/types';

import { useI18n } from '@/locales/helpers.ts';
import { useI18nUIComponents } from '@/lib/ui/mobile.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import {
    ACCOUNT_STATUS_TEXT_KEY,
    formatDay,
    formatMoney,
    formatSigned,
} from '@/lib/reconciliationWorkspace.ts';
import type { WorkspaceReviewTodo, WorkspaceReviewUncategorized } from '@/models/reconciliationWorkspace.ts';

const props = defineProps<{
    f7route: Router.Route;
}>();

const { tt } = useI18n();
const { showConfirm, showToast } = useI18nUIComponents();
const store = useReconciliationWorkspaceStore();

const categories = ['日用', '餐饮', '学习', '出行', '待分类'];

type Tab = 'overview' | 'transactions' | 'review' | 'accounts';
const tab = ref<Tab>('overview');
const reviewTab = ref<number>(0);
const categoryOpen = ref<boolean>(false);
const categoryRow = ref<WorkspaceReviewUncategorized | null>(null);

const view = computed(() => store.view);
const review = computed(() => view.value?.review ?? {
    conflict: { pending: false, decision: '', eventId: '', handAmount: 0, billAmount: 0, diff: 0 },
    todo: [],
    uncategorized: [],
});
const accounts = computed(() => view.value?.accounts ?? []);
const assets = computed(() => view.value?.home.assets ?? {
    cashAccounts: [],
    cashTotal: 0,
    debt: null,
    investment: null,
    net: null,
    complete: false,
});
const todoCount = computed<number>(() => view.value?.home.todoCount ?? 0);
const sortedRows = computed(() => (view.value?.rows ?? []).slice().reverse());
const hasFailed = computed<boolean>(() => view.value?.review.todo.some((t) => t.failed) ?? false);

function onPageAfterIn(): void {
    const queryTab = props.f7route.query ? props.f7route.query['tab'] : undefined;
    if (queryTab === 'overview' || queryTab === 'transactions' || queryTab === 'review' || queryTab === 'accounts') {
        tab.value = queryTab;
    }
    reload();
}

function reload(): void {
    store.load();
}

function showError(error: string | undefined): void {
    if (error) {
        showToast(error, 3000);
    }
}

function resolveConflict(fix: boolean): void {
    const message = fix
        ? tt('Change 16 yuan to 18 yuan, no new transaction; fix is protected from undo')
        : tt('Keep 16 yuan and record the bill difference; balance unchanged');
    showConfirm(message, () => {
        store.resolveConflict(fix).then((result) => {
            if (!result.ok) {
                showError(result.error);
            }
        });
    });
}

function resume(item: WorkspaceReviewTodo): void {
    store.resume(item.eventId).then((result) => {
        if (!result.ok) {
            showError(result.error);
        }
    });
}

function retryAll(): void {
    store.retryAll().then((result) => {
        if (!result.ok) {
            showError(result.error);
        }
    });
}

function openCategory(row: WorkspaceReviewUncategorized): void {
    categoryRow.value = row;
    categoryOpen.value = true;
}

function chooseCategory(category: string): void {
    const row = categoryRow.value;
    if (!row) {
        return;
    }
    store.editCategory([row.id], category).then((result) => {
        if (!result.ok) {
            showError(result.error);
            return;
        }
        categoryOpen.value = false;
    });
}
</script>

<style scoped>
.recon-hero-card {
    margin-top: 0;
}

.recon-hero-value {
    font-size: 28px;
    font-weight: 600;
    margin: 4px 0 12px;
    font-variant-numeric: tabular-nums;
}

.recon-hero-grid {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 8px;
}

.recon-mini-value {
    font-size: 14px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
}

.recon-hint {
    font-size: 12px;
    opacity: 0.65;
}

.recon-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 6px 0;
}

.recon-section-title {
    font-size: 16px;
    font-weight: 600;
    margin-bottom: 8px;
}

.recon-actions {
    display: flex;
    gap: 8px;
    margin-top: 12px;
}

.recon-actions > * {
    flex: 1;
}

.recon-positive {
    color: var(--f7-color-green, #2e7d32);
}

.recon-negative {
    color: var(--f7-color-red, #c62828);
}
</style>
