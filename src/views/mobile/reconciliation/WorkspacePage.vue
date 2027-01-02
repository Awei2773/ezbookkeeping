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
                            {{ tt('To Process') }} ({{ activeTodos.length }})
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
                    <f7-list strong inset dividers v-if="activeTodos.length > 0">
                        <f7-list-item v-for="t in activeTodos" :key="t.eventId" :title="t.name"
                                      :subtitle="`${t.bookDay || '—'} · ${t.sourceLabel}${t.accountName ? ' · ' + t.accountName : ''}`"
                                      :text="t.kind === 'question' ? reasonLabel(t.reasonKey) : (t.held ? tt('Held') : '')">
                            <template #after>
                                <div class="review-mobile-after">
                                    <span :class="t.amount > 0 ? 'recon-positive' : 'recon-negative'">{{ formatSigned(t.amount) }}</span>
                                    <f7-button v-if="t.kind === 'question'" small round @click="openReviewDetail(t)">{{ tt('Details') }}</f7-button>
                                    <f7-button v-else small round :disabled="!t.canResume || store.loading" @click="resume(t)">{{ tt('Confirm Entry') }}</f7-button>
                                </div>
                            </template>
                        </f7-list-item>
                    </f7-list>
                    <f7-block strong inset v-else>{{ tt('No Unfinished Events') }}</f7-block>
                    <template v-if="heldTodos.length > 0">
                        <f7-block-title>{{ tt('Held') }} ({{ heldTodos.length }})</f7-block-title>
                        <f7-list strong inset dividers>
                            <f7-list-item v-for="t in heldTodos" :key="t.eventId" :title="t.name"
                                          :subtitle="`${t.bookDay || '—'} · ${t.sourceLabel}${t.accountName ? ' · ' + t.accountName : ''}`"
                                          :after="formatSigned(t.amount)" link="#" @click="openReviewDetail(t)">
                                <template #text><span class="recon-hint">{{ tt('Held') }}</span></template>
                            </f7-list-item>
                        </f7-list>
                    </template>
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

        <f7-popup push swipe-to-close :opened="reviewDetailOpen" @popup:closed="closeReviewDetail">
            <f7-page>
                <f7-navbar>
                    <div class="swipe-handler"></div>
                    <f7-nav-left>
                        <f7-link @click="closeReviewDetail">{{ tt('Close') }}</f7-link>
                    </f7-nav-left>
                    <f7-nav-title>{{ tt('Pending Event') }}</f7-nav-title>
                </f7-navbar>
                <template v-if="reviewDetail">
                    <f7-block strong inset>
                        <div class="review-mobile-detail-title">{{ reviewDetail.event.name }}</div>
                        <div class="review-mobile-detail-amount" :class="{ 'recon-positive': reviewDetail.event.amount > 0 }">
                            {{ formatSigned(reviewDetail.event.amount) }}
                        </div>
                        <div class="recon-hint">{{ reviewDetail.event.bookDay }} · {{ reviewDetail.event.sourceLabel }} · {{ reviewDetail.event.accountName }}</div>
                        <div class="recon-hint" v-if="reviewDetail.event.description">{{ reviewDetail.event.description }}</div>
                        <div class="recon-hint">{{ reviewDetail.event.reason }}</div>
                        <div class="recon-hint" v-if="reviewDetail.fileNames?.length">{{ tt('Bill File') }}: {{ reviewDetail.fileNames.join('、') }}</div>
                        <div class="recon-hint" v-if="reviewDetail.status">{{ tt('Status') }}: {{ reviewDetail.status }}</div>
                    </f7-block>

                    <template v-if="reviewDetail.candidates?.length">
                        <f7-block-title>{{ candidateSectionTitle }}</f7-block-title>
                        <f7-list strong inset dividers>
                            <f7-list-item v-for="c in reviewDetail.candidates" :key="c.id" link="#"
                                          :title="c.name"
                                          :subtitle="`${c.bookDay} · ${c.sourceLabel} · ${c.accountName}`"
                                          :text="`${c.posted ? tt('Posted') : tt('Not Posted')}${c.description ? ' · ' + c.description : ''}`"
                                          :after="formatSigned(c.amount)"
                                          @click="selectedCandidate = c.id">
                                <template #media>
                                    <span class="review-mobile-radio">{{ selectedCandidate === c.id ? '●' : '○' }}</span>
                                </template>
                            </f7-list-item>
                        </f7-list>
                    </template>

                    <template v-if="reviewDetail.resolutionKind === 'investment' && reviewDetail.accountOptions?.length">
                        <f7-block-title>{{ tt('Select Investment Account') }}</f7-block-title>
                        <f7-list strong inset dividers>
                            <f7-list-item v-for="a in reviewDetail.accountOptions" :key="a.accountId" link="#"
                                          :title="a.name"
                                          :after="selectedAccount === a.accountId ? tt('Selected') : ''"
                                          @click="selectedAccount = a.accountId">
                                <template #media>
                                    <span class="review-mobile-radio">{{ selectedAccount === a.accountId ? '●' : '○' }}</span>
                                </template>
                            </f7-list-item>
                        </f7-list>
                    </template>

                    <template v-if="reviewDetail.resolutionKind === 'component' && reviewDetail.accountOptions?.length">
                        <f7-block-title>{{ tt('Funding Components') }}</f7-block-title>
                        <f7-block strong inset>
                            <div class="review-mobile-component" v-for="(row, index) in componentRows" :key="index">
                                <select v-model="row.accountId" class="review-mobile-select">
                                    <option v-for="a in reviewDetail.accountOptions" :key="a.accountId" :value="a.accountId">{{ a.name }}</option>
                                </select>
                                <input v-model="row.amount" class="review-mobile-amount" type="number" min="0" step="0.01" />
                                <f7-link @click="removeComponentRow(index)" :class="{ 'disabled': componentRows.length <= 1 }">{{ tt('Remove') }}</f7-link>
                            </div>
                            <f7-button small outline @click="addComponentRow">{{ tt('Add Component') }}</f7-button>
                            <div class="recon-hint margin-top-half">
                                {{ tt('Component Total') }} {{ formatMoney(componentTotal) }} / {{ formatMoney(componentTarget) }}
                            </div>
                        </f7-block>
                    </template>

                    <f7-block strong inset class="review-mobile-actions">
                        <f7-button v-if="reviewDetail.actions.includes('hold') && !reviewDetail.event.held" fill round
                                   :class="{ 'disabled': store.loading || store.reviewActionLoading }"
                                   @click="doDecision('hold')">{{ tt('Hold') }}</f7-button>
                        <f7-button v-if="reviewDetail.actions.includes('unhold')" fill round
                                   :class="{ 'disabled': store.loading || store.reviewActionLoading }"
                                   @click="doDecision('unhold')">{{ tt('Unhold') }}</f7-button>
                        <f7-button v-if="reviewDetail.actions.includes('independent')" outline round
                                   :class="{ 'disabled': store.loading || store.reviewActionLoading || (reviewDetail.resolutionKind === 'component' && !componentValid) }"
                                   @click="doDecision('independent')">{{ reviewDetail.resolutionKind === 'component' ? tt('Split Entry') : tt('Independent Entry') }}</f7-button>
                        <f7-button v-if="reviewDetail.actions.includes('transfer')" fill round
                                   :class="{ 'disabled': store.loading || store.reviewActionLoading || !selectedAccount }"
                                   @click="doDecision('transfer')">{{ tt('Confirm Transfer') }}</f7-button>
                        <f7-button v-if="reviewDetail.actions.includes('merge')" fill round
                                   :class="{ 'disabled': store.loading || store.reviewActionLoading || !selectedCandidate }"
                                   @click="doDecision('merge')">
                            {{ reviewDetail.resolutionKind === 'platformEvidence' ? tt('Merge To Selected Order') : tt('Merge To Selected Entry') }}
                        </f7-button>
                    </f7-block>
                </template>
            </f7-page>
        </f7-popup>
    </f7-page>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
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
import type { WorkspaceReviewAction, WorkspaceReviewTodo, WorkspaceReviewUncategorized } from '@/models/reconciliationWorkspace.ts';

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
const reviewDetailOpen = ref<boolean>(false);
const selectedCandidate = ref<string>('');
const selectedAccount = ref<string>('');
const componentRows = ref<{ accountId: string; amount: string }[]>([]);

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
const activeTodos = computed(() => review.value.todo.filter((t) => !t.held));
const heldTodos = computed(() => review.value.todo.filter((t) => t.held));
const reviewDetail = computed(() => store.reviewDetail);
const componentTarget = computed(() => Math.abs(reviewDetail.value?.event.amount ?? 0));
const componentTotal = computed(() => componentRows.value.reduce((sum, row) => sum + toCents(row.amount), 0));
const componentValid = computed(() => componentRows.value.length > 0
    && componentRows.value.every((row) => !!row.accountId && toCents(row.amount) > 0)
    && componentTotal.value === componentTarget.value);
const candidateSectionTitle = computed(() => {
    if (reviewDetail.value?.resolutionKind === 'platformEvidence') {
        return tt('Candidate Platform Orders');
    }
    return tt('Candidate Original Entries');
});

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

function toCents(value: string | number): number {
    const numberValue = Number(value);
    if (!Number.isFinite(numberValue)) {
        return 0;
    }
    return Math.round(numberValue * 100);
}

function centsToInput(cents: number): string {
    return (Math.abs(cents) / 100).toFixed(2);
}

function reasonLabelKey(key: string): string {
    switch (key) {
        case 'investment-account':
            return 'Review Reason Investment Account';
        case 'refund-multiple':
            return 'Review Reason Refund Multiple';
        case 'component-multiple':
            return 'Review Reason Component Multiple';
        case 'refund-missing':
            return 'Review Reason Refund Missing';
        case 'component-missing':
            return 'Review Reason Component Missing';
        default:
            return 'Review Reason Other';
    }
}

function reasonLabel(key: string): string {
    return tt(reasonLabelKey(key));
}

function openReviewDetail(item: WorkspaceReviewTodo): void {
    reviewDetailOpen.value = true;
    store.openReviewDetail(item.eventId).then(() => {
        if (!store.reviewDetail) {
            reviewDetailOpen.value = false;
            showError(store.errorMessage || undefined);
        }
    });
}

function closeReviewDetail(): void {
    reviewDetailOpen.value = false;
    store.closeReviewDetail();
}

function doDecision(action: WorkspaceReviewAction): void {
    const value = reviewDetail.value;
    if (!value) {
        return;
    }
    let request: { action: WorkspaceReviewAction; candidateId?: string; accountId?: string; components?: { accountId: string; sourceAmount: number }[] } = { action };
    if (action === 'merge') {
        if (!selectedCandidate.value) {
            return;
        }
        request = { action, candidateId: selectedCandidate.value };
    } else if (action === 'transfer') {
        if (!selectedAccount.value) {
            return;
        }
        request = { action, accountId: selectedAccount.value };
    } else if (action === 'independent' && value.resolutionKind === 'component') {
        if (!componentValid.value) {
            return;
        }
        const sign = value.event.amount < 0 ? -1 : 1;
        request = {
            action,
            components: componentRows.value.map((row) => ({
                accountId: row.accountId,
                sourceAmount: toCents(row.amount) * sign,
            })),
        };
    }
    store.decideReview(request).then((result) => {
        if (!result.ok) {
            showError(result.error);
        }
    });
}

function addComponentRow(): void {
    const accountId = reviewDetail.value?.accountOptions[0]?.accountId || '';
    componentRows.value.push({ accountId, amount: '' });
}

function removeComponentRow(index: number): void {
    if (componentRows.value.length > 1) {
        componentRows.value.splice(index, 1);
    }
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

watch(() => store.reviewDetail, (value) => {
    if (!value) {
        selectedCandidate.value = '';
        selectedAccount.value = '';
        componentRows.value = [];
        reviewDetailOpen.value = false;
        return;
    }
    selectedCandidate.value = value.candidates?.[0]?.id || '';
    const suggestedAccount = value.accountOptions?.find((a) => a.suggested) || value.accountOptions?.[0];
    selectedAccount.value = suggestedAccount?.accountId || '';
    if (value.resolutionKind === 'component') {
        if (value.components?.length) {
            componentRows.value = value.components.map((component) => ({
                accountId: component.accountId,
                amount: centsToInput(component.sourceAmount),
            }));
        } else {
            const defaultAccount = value.accountOptions?.find((a) => a.accountId === value.event.accountId) || value.accountOptions?.[0];
            componentRows.value = [{
                accountId: defaultAccount?.accountId || '',
                amount: centsToInput(value.event.amount),
            }];
        }
    } else {
        componentRows.value = [];
    }
});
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

.review-mobile-after {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 4px;
}

.review-mobile-detail-title {
    font-size: 18px;
    font-weight: 600;
    margin-bottom: 4px;
}

.review-mobile-detail-amount {
    font-size: 20px;
    font-weight: 700;
    margin-bottom: 6px;
    font-variant-numeric: tabular-nums;
}

.review-mobile-radio {
    color: var(--f7-theme-color, #c67e48);
    font-size: 16px;
}

.review-mobile-component {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 100px auto;
    gap: 8px;
    align-items: center;
    margin-bottom: 8px;
}

.review-mobile-select,
.review-mobile-amount {
    width: 100%;
    padding: 6px 8px;
    border: 1px solid rgba(54, 47, 42, .2);
    border-radius: 6px;
    background: #fff;
    font-size: 13px;
}

.review-mobile-actions {
    display: flex;
    flex-direction: column;
    gap: 8px;
}
</style>
