<template>
    <div v-if="view" class="review-center">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Pending Review Center') }}</h1>
                <div class="recon-muted">{{ tt('Amount issues and posted uncategorized rows handled separately') }}</div>
            </div>
        </div>

        <v-tabs v-model="store.reviewTab" density="compact" class="mb-3">
            <v-tab :value="0">{{ tt('Amount Differences') }} {{ conflict.pending ? 1 : 0 }}</v-tab>
            <v-tab :value="1">{{ tt('To Process') }} {{ activeTodos.length }}</v-tab>
            <v-tab :value="2">{{ tt('Uncategorized') }} {{ review.uncategorized.length }}</v-tab>
        </v-tabs>

        <!-- 金额差异 -->
        <template v-if="store.reviewTab === 0">
            <v-card v-if="conflict.pending" variant="outlined" class="mb-3">
                <v-card-title>{{ tt('Amount Differences') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row"><div>{{ tt('Manual Entry') }}</div><div class="recon-amount">{{ formatMoney(conflict.handAmount) }}</div></div>
                    <div class="recon-row"><div>{{ tt('Statement') }}</div><div class="recon-amount">{{ formatMoney(conflict.billAmount) }}</div></div>
                    <v-alert type="warning" variant="tonal" density="compact" class="mt-3 mb-0">
                        <div class="font-weight-medium">{{ tt('Difference') }} {{ formatMoney(conflict.diff) }}</div>
                        <div class="recon-muted">{{ tt('Transactions with amount or account mismatch appear here') }}</div>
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
                <v-btn size="small" color="primary" variant="tonal" @click="openNativeTransactions">{{ tt('View Transactions') }}</v-btn>
            </v-alert>

            <v-card variant="outlined">
                <v-card-title>{{ tt('Next Step') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row cursor-pointer" @click="store.go('coverage')">
                        <div>
                            <div class="font-weight-medium">{{ tt('Reconciliation') }}</div>
                            <div class="recon-muted">{{ tt('Check coverage and verify closing balance') }}</div>
                        </div>
                        <v-btn variant="text">{{ tt('Open') }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>
        </template>

        <!-- 待处理 -->
        <v-card v-if="store.reviewTab === 1" variant="outlined" class="review-pending-card">
            <div class="review-toolbar">
                <span class="review-toolbar-title">{{ tt('Unposted Events') }}</span>
                <span class="review-count-badge">{{ activeTodos.length }}</span>
                <span class="recon-muted review-toolbar-hint">{{ tt('Filter By Exception Type') }}</span>
            </div>
            <div class="review-filters">
                <v-chip size="small" class="review-filter-chip"
                        :class="{ 'review-filter-chip--active': store.reviewFilter === 'all' }"
                        :variant="store.reviewFilter === 'all' ? 'flat' : 'outlined'"
                        :color="store.reviewFilter === 'all' ? 'primary' : undefined"
                        @click="store.setReviewFilter('all')">
                    {{ tt('All') }} <span class="review-filter-count">{{ activeTodos.length }}</span>
                </v-chip>
                <v-chip v-for="f in reasonFilters" :key="f.key" size="small"
                        class="review-filter-chip"
                        :class="{ 'review-filter-chip--active': store.reviewFilter === f.key }"
                        :variant="store.reviewFilter === f.key ? 'flat' : 'outlined'"
                        :color="store.reviewFilter === f.key ? 'primary' : undefined"
                        @click="store.setReviewFilter(f.key)">
                    {{ reasonLabel(f.key) }} <span class="review-filter-count">{{ f.count }}</span>
                </v-chip>
                <v-chip v-if="heldTodos.length > 0" size="small"
                        class="review-filter-chip"
                        :class="{ 'review-filter-chip--active': store.reviewFilter === 'held' }"
                        :variant="store.reviewFilter === 'held' ? 'flat' : 'outlined'"
                        :color="store.reviewFilter === 'held' ? 'primary' : undefined"
                        @click="store.setReviewFilter('held')">
                    {{ tt('Held') }} <span class="review-filter-count">{{ heldTodos.length }}</span>
                </v-chip>
            </div>
            <div class="review-filter-controls">
                <v-text-field v-model="store.reviewSearch" density="compact" variant="outlined" hide-details
                              :placeholder="tt('Search')" style="flex: 0 0 210px; width: 210px;" />
                <v-select v-model="store.reviewSource" :items="sourceFilterItems" item-title="title" item-value="value"
                          density="compact" variant="outlined" hide-details style="flex: 0 0 145px; width: 145px;" />
                <v-select v-model="store.reviewAccount" :items="accountFilterItems" item-title="title" item-value="value"
                          density="compact" variant="outlined" hide-details style="flex: 0 0 145px; width: 145px;" />
            </div>

            <div class="review-split">
                <div class="review-list">
                    <div class="list-head">
                        <span>{{ tt('Date') }}</span>
                        <span>{{ tt('Events') }}</span>
                        <span>{{ tt('Amount') }}</span>
                    </div>
                    <div class="review-list-scroll">
                    <div class="review-list-body" ref="listScrollRef" @scroll="onBodyScroll('list')">
                        <div v-if="filteredTodos.length === 0" class="review-empty">{{ tt('No Unfinished Events') }}</div>
                        <div v-for="t in filteredTodos" :key="t.eventId" class="review-item"
                             :class="{ selected: detailEventId === t.eventId, held: t.held }"
                             @click="selectEvent(t)">
                            <div class="review-item-date">{{ t.bookDay || '—' }}</div>
                            <div class="review-item-main">
                                <div class="review-item-name">{{ t.name }}</div>
                                <div class="review-item-meta">
                                    <span class="review-item-source">
                                        {{ t.sourceLabel }}<template v-if="t.accountName"> · {{ t.accountName }}</template>
                                    </span>
                                    <v-chip v-if="t.held" size="x-small" color="grey" variant="tonal">{{ tt('Held') }}</v-chip>
                                    <v-chip v-else-if="t.kind === 'question'" size="x-small" color="warning" variant="tonal"
                                            class="review-reason-chip"
                                            :class="{ 'review-reason-chip--neutral': t.reasonKey === 'refund-missing' }">
                                        {{ reasonLabel(t.reasonKey) }}
                                    </v-chip>
                                    <v-chip v-else size="x-small" color="info" variant="tonal">
                                        {{ t.kind === 'deferred' ? tt('Pending Entry') : tt('Reopened Entry') }}
                                    </v-chip>
                                </div>
                            </div>
                            <div class="review-item-right">
                                <div class="review-item-amount" :class="{ positive: t.amount > 0 }">{{ formatSigned(t.amount) }}</div>
                            </div>
                        </div>
                    </div>
                    <div class="review-scrollbar-wrapper review-scrollbar--list"
                         :class="{ visible: listScrollbar.visible }" aria-hidden="true">
                        <div class="review-scrollbar-thumb"
                             :style="{ top: `${listScrollbar.top}px`, height: `${listScrollbar.height}px` }"></div>
                    </div>
                    </div>
                </div>

                <aside class="review-detail" v-if="detail || store.reviewDetailLoading">
                    <template v-if="detail">
                        <div class="review-detail-scroll">
                        <div class="review-detail-body" ref="detailScrollRef" @scroll="onBodyScroll('detail')">
                        <div class="review-detail-head">
                            <div class="review-detail-heading">
                                <div class="review-detail-kicker">{{ tt('Pending Event') }}</div>
                                <h3 class="review-detail-title">{{ detail.event.name }}</h3>
                                <div class="review-detail-amount" :class="{ positive: detail.event.amount > 0 }">
                                    {{ formatSigned(detail.event.amount) }}
                                </div>
                            </div>
                            <span v-if="detail.event.held" class="review-detail-status review-detail-status--held">
                                {{ tt('Held') }}
                            </span>
                            <span v-else-if="detail.event.kind !== 'question'" class="review-detail-status review-detail-status--info">
                                {{ detail.event.kind === 'deferred' ? tt('Pending Entry') : tt('Reopened Entry') }}
                            </span>
                            <span v-else class="review-detail-status">
                                {{ reasonLabel(detail.event.reasonKey) }}
                            </span>
                        </div>

                        <div class="review-info-grid">
                            <div class="review-info-item">
                                <div class="review-info-label">{{ tt('Date') }}</div>
                                <div class="review-info-value">{{ detail.event.bookDay || '—' }}</div>
                            </div>
                            <div class="review-info-item">
                                <div class="review-info-label">{{ tt('Source') }}</div>
                                <div class="review-info-value">{{ detail.event.sourceLabel }}</div>
                            </div>
                            <div class="review-info-item">
                                <div class="review-info-label">{{ tt('Account') }}</div>
                                <div class="review-info-value">{{ detail.event.accountName || '—' }}</div>
                            </div>
                            <div class="review-info-item">
                                <div class="review-info-label">{{ tt('Status') }}</div>
                                <div class="review-info-value">{{ detail.status || '—' }}</div>
                            </div>
                            <div class="review-info-item wide" v-if="detail.fileNames?.length">
                                <div class="review-info-label">{{ tt('Bill File') }}</div>
                                <div class="review-info-value">{{ tt('Batch') }} #{{ detail.batchSeq }} · {{ detail.fileNames.join('、') }}</div>
                            </div>
                        </div>
                        <v-btn variant="text" size="small" class="review-evidence-link"
                               :prepend-icon="mdiFileDocumentOutline"
                               @click="evidenceOpen = true">
                            {{ tt('View Bill Details') }}
                        </v-btn>

                        <template v-if="detail.candidates?.length">
                            <div class="review-section-head">
                                <span class="review-section-title">{{ candidateSectionTitle }}</span>
                                <span class="review-section-count">{{ detail.candidates.length }}</span>
                            </div>
                            <div v-for="c in detail.candidates" :key="c.id" class="review-candidate"
                                 :class="{ selected: selectedCandidate === c.id }"
                                 @click="selectedCandidate = c.id">
                                <input type="radio" class="review-radio" name="review-candidate"
                                       :checked="selectedCandidate === c.id" @click.stop="selectedCandidate = c.id" />
                                <div class="review-candidate-main">
                                    <div class="review-candidate-name">{{ c.name }}</div>
                                    <div class="review-candidate-meta">
                                        {{ c.bookDay }} · {{ c.sourceLabel }} · {{ c.accountName }} · {{ c.posted ? tt('Posted') : tt('Not Posted') }}<template v-if="c.transactionId"> · {{ c.transactionId }}</template>
                                    </div>
                                    <div class="review-candidate-meta" v-if="c.description">{{ c.description }}</div>
                                    <div class="review-candidate-tags" v-if="c.matchTags?.length">
                                        <span class="review-tag" v-for="tag in c.matchTags" :key="tag">{{ tag }}</span>
                                    </div>
                                </div>
                                <div class="review-candidate-amount">{{ formatSigned(c.amount) }}</div>
                            </div>
                        </template>

                        <template v-if="detail.accountOptions?.length && detail.resolutionKind === 'investment'">
                            <div class="review-section-head">
                                <span class="review-section-title">{{ tt('Select Investment Account') }}</span>
                                <span class="review-section-count">{{ detail.accountOptions.length }}</span>
                            </div>
                            <div v-for="a in detail.accountOptions" :key="a.accountId" class="review-account-option"
                                 :class="{ selected: selectedAccount === a.accountId }"
                                 @click="selectedAccount = a.accountId">
                                <input type="radio" class="review-radio" name="review-account"
                                       :checked="selectedAccount === a.accountId" @click.stop="selectedAccount = a.accountId" />
                                <span class="review-account-name">{{ a.name }}</span>
                                <v-chip v-if="a.suggested" size="x-small" color="primary" variant="tonal">
                                    {{ tt('Suggested') }}
                                </v-chip>
                            </div>
                        </template>

                        <template v-if="detail.resolutionKind === 'component' && detail.accountOptions?.length">
                            <div class="review-section-head">
                                <span class="review-section-title">{{ tt('Funding Components') }}</span>
                            </div>
                            <div v-for="(row, index) in componentRows" :key="index" class="review-component-row">
                                <v-select density="compact" variant="outlined" hide-details
                                          :items="detail.accountOptions" item-title="name" item-value="accountId"
                                          v-model="row.accountId" />
                                <v-text-field density="compact" variant="outlined" hide-details
                                              type="number" min="0" step="0.01" prefix="¥"
                                              v-model="row.amount" />
                                <v-btn :icon="mdiClose" size="small" variant="text"
                                       :disabled="componentRows.length <= 1"
                                       @click="removeComponentRow(index)" />
                            </div>
                            <v-btn variant="text" size="small" @click="addComponentRow">{{ tt('Add Component') }}</v-btn>
                            <div class="recon-muted review-component-total">
                                {{ tt('Component Total') }} {{ formatMoney(componentTotal) }} / {{ formatMoney(componentTarget) }}
                            </div>
                        </template>
                        </div>
                        <div class="review-scrollbar-wrapper review-scrollbar--detail"
                             :class="{ visible: detailScrollbar.visible }" aria-hidden="true">
                            <div class="review-scrollbar-thumb"
                                 :style="{ top: `${detailScrollbar.top}px`, height: `${detailScrollbar.height}px` }"></div>
                        </div>
                        </div>

                        <div class="review-actions">
                            <template v-if="detail.event.kind === 'question'">
                                <v-btn v-if="detail.actions.includes('unhold')" variant="text"
                                       class="review-action-muted"
                                       :disabled="store.loading || store.reviewActionLoading"
                                       @click="doDecision('unhold')">
                                    {{ tt('Unhold') }}
                                </v-btn>
                                <v-btn v-else-if="detail.actions.includes('hold')" variant="text"
                                       class="review-action-muted"
                                       :disabled="store.loading || store.reviewActionLoading"
                                       @click="doDecision('hold')">
                                    {{ tt('Hold') }}
                                </v-btn>
                                <v-spacer />
                                <v-btn v-if="detail.actions.includes('independent')" variant="outlined"
                                       class="review-action-neutral"
                                       :disabled="store.loading || store.reviewActionLoading || (detail.resolutionKind === 'component' && !componentValid)"
                                       @click="doDecision('independent')">
                                    {{ detail.resolutionKind === 'component' ? tt('Split Entry') : tt('Independent Entry') }}
                                </v-btn>
                                <v-btn v-if="detail.actions.includes('transfer')" color="primary" variant="flat"
                                       class="review-action-primary"
                                       :disabled="store.loading || store.reviewActionLoading || !selectedAccount"
                                       @click="doDecision('transfer')">
                                    {{ tt('Confirm Transfer') }}
                                </v-btn>
                                <v-btn v-if="detail.actions.includes('merge')" color="primary" variant="flat"
                                       class="review-action-primary"
                                       :disabled="store.loading || store.reviewActionLoading || !selectedCandidate"
                                       @click="doDecision('merge')">
                                    {{ detail.resolutionKind === 'platformEvidence' ? tt('Merge To Selected Order') : tt('Merge To Selected Entry') }}
                                </v-btn>
                            </template>
                            <template v-else>
                                <v-spacer />
                                <v-btn color="primary" variant="flat"
                                       class="review-action-primary"
                                       :disabled="!detail.event.canResume || store.loading || store.reviewActionLoading"
                                       @click="confirmEntry">
                                    {{ tt('Confirm Entry') }}
                                </v-btn>
                            </template>
                        </div>
                    </template>
                    <div v-else class="review-detail-loading">
                        <v-progress-circular indeterminate size="28" />
                    </div>
                </aside>
                <aside v-else class="review-detail review-detail-empty">
                    <div>{{ tt('Select An Event To View Details') }}</div>
                </aside>
            </div>
        </v-card>

        <!-- 待分类 -->
        <v-card v-if="store.reviewTab === 2" variant="outlined">
            <v-card-title class="d-flex align-center flex-wrap ga-2">
                <span>{{ tt('Posted, Uncategorized') }}</span>
            </v-card-title>
            <v-card-text>
                <div v-if="review.uncategorized.length === 0" class="recon-muted">{{ tt('All Categorized') }}</div>
                <div class="recon-row" v-for="r in review.uncategorized" :key="r.id">
                    <div>
                        <div class="font-weight-medium">{{ r.dateText }} {{ r.title }}</div>
                        <div class="recon-muted">{{ r.accountName }} · {{ r.source }}</div>
                    </div>
                    <v-select density="compact" hide-details variant="outlined" style="max-width: 130px;" :label="tt('Category')"
                              :items="categoryOptions" :model-value="r.category"
                              @update:model-value="(v) => assignCategory(r.id, v)" />
                </div>
            </v-card-text>
        </v-card>

        <v-dialog v-model="evidenceOpen" max-width="800">
            <v-card v-if="detail" class="review-evidence-dialog">
                <header class="review-evidence-head">
                    <div class="review-evidence-title-row">
                        <div class="review-evidence-title-icon">
                            <v-icon :icon="mdiFileDocumentOutline" size="24" />
                        </div>
                        <h2 class="review-evidence-title">{{ tt('Bill Voucher') }}</h2>
                    </div>
                    <button type="button" class="review-evidence-close-icon"
                            :aria-label="tt('Close')" @click="evidenceOpen = false">
                        <v-icon :icon="mdiClose" size="18" />
                    </button>
                </header>

                <div class="review-evidence-body">
                    <div class="review-evidence-summary">
                        <div>
                            <div class="review-evidence-summary-label">{{ tt('Related Event') }}</div>
                            <div class="review-evidence-summary-name">{{ detail.event.name }}</div>
                            <div class="review-evidence-summary-status" v-if="detail.status">
                                <span class="review-evidence-status-chip">
                                    <span class="review-evidence-status-dot"></span>{{ detail.status }}
                                </span>
                            </div>
                        </div>
                        <div class="review-evidence-summary-right">
                            <div class="review-evidence-summary-label">{{ tt('Event Amount') }}</div>
                            <div class="review-evidence-summary-amount" :class="{ 'review-evidence-positive': detail.event.amount > 0 }">
                                {{ formatSigned(detail.event.amount) }}
                            </div>
                        </div>
                    </div>

                    <section class="review-evidence-section">
                        <div class="review-evidence-section-title">{{ tt('Event Information') }}</div>
                        <div class="review-evidence-fields">
                            <div class="review-evidence-field">
                                <div class="review-evidence-field-label">{{ tt('Date') }}</div>
                                <div class="review-evidence-field-value">{{ detail.event.bookDay || '—' }}</div>
                            </div>
                            <div class="review-evidence-field">
                                <div class="review-evidence-field-label">{{ tt('Source') }}</div>
                                <div class="review-evidence-field-value">{{ detail.event.sourceLabel }}</div>
                            </div>
                            <div class="review-evidence-field">
                                <div class="review-evidence-field-label">{{ tt('Account') }}</div>
                                <div class="review-evidence-field-value">{{ detail.event.accountName || '—' }}</div>
                            </div>
                            <div class="review-evidence-field" v-if="detail.transactionType">
                                <div class="review-evidence-field-label">{{ tt('Transaction Type') }}</div>
                                <div class="review-evidence-field-value">{{ detail.transactionType }}</div>
                            </div>
                            <div class="review-evidence-field wide" v-if="detail.event.description">
                                <div class="review-evidence-field-label">{{ tt('Description') }}</div>
                                <div class="review-evidence-field-value">{{ detail.event.description }}</div>
                            </div>
                            <div class="review-evidence-field wide" v-if="detail.externalId">
                                <div class="review-evidence-field-label">{{ tt('Transaction ID') }}</div>
                                <div class="review-evidence-field-value">{{ detail.externalId }}</div>
                            </div>
                        </div>
                    </section>

                    <section class="review-evidence-section">
                        <div class="review-evidence-section-title">{{ tt('Review Reason') }}</div>
                        <div class="review-evidence-reason">
                            <div class="review-evidence-reason-icon">
                                <v-icon :icon="mdiAlertOutline" size="16" />
                            </div>
                            <div class="review-evidence-reason-text">{{ detail.event.reason || '—' }}</div>
                        </div>
                    </section>

                    <section class="review-evidence-section" v-if="detail.fileNames?.length">
                        <div class="review-evidence-section-title">{{ tt('Bill File') }}</div>
                        <div class="review-evidence-file-card">
                            <div class="review-evidence-file-icon">
                                <v-icon :icon="mdiFileDocumentOutline" size="22" />
                            </div>
                            <div class="review-evidence-file-main">
                                <div class="review-evidence-file-row" v-for="(fileName, index) in detail.fileNames" :key="index">
                                    <div class="review-evidence-file-name">{{ fileName }}</div>
                                    <span class="review-evidence-file-type">{{ fileExtension(fileName) }}</span>
                                </div>
                                <div class="review-evidence-file-meta">
                                    {{ tt('Batch') }} #{{ detail.batchSeq }} · {{ tt('Event Index') }} {{ detail.event.eventIndex }} · {{ tt('Preview Revision') }} {{ detail.previewRev }}
                                </div>
                            </div>
                        </div>
                    </section>
                </div>

                <footer class="review-evidence-footer">
                    <div class="review-evidence-readonly">
                        <v-icon :icon="mdiLockOutline" size="14" />
                        <span>{{ tt('Read Only') }}</span>
                    </div>
                    <button type="button" class="review-evidence-close-btn" @click="evidenceOpen = false">
                        {{ tt('Close') }}
                    </button>
                </footer>
            </v-card>
        </v-dialog>

        <v-dialog :model-value="confirmType !== null" max-width="420" @update:model-value="cancelConfirm">
            <v-card>
                <v-card-title>{{ confirmType === 'fix' ? tt('Fix Existing Transaction') : tt('Keep Original Manual Entry') }}</v-card-title>
                <v-card-text>
                    {{ confirmType === 'fix' ? `${tt('Fix By Statement')} ${formatMoney(conflict.handAmount)} → ${formatMoney(conflict.billAmount)}` : tt('Keep Original Manual Entry') }}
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
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import {
    mdiAlertOutline,
    mdiClose,
    mdiFileDocumentOutline,
    mdiLockOutline,
} from '@mdi/js';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import { useTransactionCategoriesStore } from '@/stores/transactionCategory.ts';
import { CategoryType } from '@/core/category.ts';
import { formatMoney, formatSigned } from '@/lib/reconciliationWorkspace.ts';
import type {
    WorkspaceReviewAction,
    WorkspaceReviewTodo,
} from '@/models/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();
const router = useRouter();
const transactionCategoriesStore = useTransactionCategoriesStore();

const view = computed(() => store.view);
const review = computed(() => view.value?.review ?? {
    conflict: { pending: false, decision: '', eventId: '', handAmount: 0, billAmount: 0, diff: 0 },
    todo: [],
    uncategorized: [],
});
const conflict = computed(() => review.value.conflict);
const categoryOptions = computed<string[]>(() => {
    const names = new Set<string>();
    for (const type of [CategoryType.Expense, CategoryType.Income, CategoryType.Transfer]) {
        const categories = transactionCategoriesStore.allTransactionCategories[type] ?? [];
        for (const category of categories) {
            if (category.hidden) {
                continue;
            }
            for (const subCategory of category.subCategories ?? []) {
                if (!subCategory.hidden) {
                    names.add(subCategory.name);
                }
            }
        }
    }
    return Array.from(names);
});
const activeTodos = computed(() => review.value.todo.filter((t) => !t.held));
const heldTodos = computed(() => review.value.todo.filter((t) => t.held));
const reasonFilters = computed(() => {
    const keys = ['investment-account', 'refund-multiple', 'component-multiple', 'refund-missing', 'component-missing'];
    return keys.map((key) => ({
        key,
        count: activeTodos.value.filter((t) => t.reasonKey === key).length,
    })).filter((item) => item.count > 0);
});
const sourceFilterItems = computed(() => {
    const values = Array.from(new Set(activeTodos.value.map((t) => t.sourceLabel).filter((value) => !!value))).sort();
    return [{ title: tt('All Sources'), value: '' }, ...values.map((value) => ({ title: value, value }))];
});
const accountFilterItems = computed(() => {
    const values = Array.from(new Set(activeTodos.value.map((t) => t.accountName).filter((value) => !!value))).sort();
    return [{ title: tt('All Accounts'), value: '' }, ...values.map((value) => ({ title: value, value }))];
});
const filteredTodos = computed(() => {
    let list: WorkspaceReviewTodo[];
    if (store.reviewFilter === 'held') {
        list = heldTodos.value;
    } else if (store.reviewFilter === 'all') {
        list = activeTodos.value;
    } else {
        list = activeTodos.value.filter((t) => t.reasonKey === store.reviewFilter);
    }
    const search = store.reviewSearch.trim().toLowerCase();
    if (search) {
        list = list.filter((t) => `${t.name} ${t.description} ${t.reason} ${t.accountName}`.toLowerCase().includes(search));
    }
    if (store.reviewSource) {
        list = list.filter((t) => t.sourceLabel === store.reviewSource);
    }
    if (store.reviewAccount) {
        list = list.filter((t) => t.accountName === store.reviewAccount);
    }
    return list;
});
const detail = computed(() => store.reviewDetail);
const detailEventId = computed(() => store.reviewDetailEventId);

const selectedCandidate = ref<string>('');
const selectedAccount = ref<string>('');
const componentRows = ref<{ accountId: string; amount: string }[]>([]);
const evidenceOpen = ref<boolean>(false);
type ReviewScrollbarKind = 'list' | 'detail';
const listScrollRef = ref<HTMLElement | null>(null);
const detailScrollRef = ref<HTMLElement | null>(null);
const listScrollbar = reactive({ top: 0, height: 0, visible: false });
const detailScrollbar = reactive({ top: 0, height: 0, visible: false });
const scrollbarHideTimers: Record<ReviewScrollbarKind, number | undefined> = { list: undefined, detail: undefined };
const SCROLLBAR_HIDE_DELAY = 900;

function scrollbarBody(kind: ReviewScrollbarKind): HTMLElement | null {
    return kind === 'list' ? listScrollRef.value : detailScrollRef.value;
}

function scrollbarState(kind: ReviewScrollbarKind): { top: number; height: number; visible: boolean } {
    return kind === 'list' ? listScrollbar : detailScrollbar;
}

function measureScrollbar(kind: ReviewScrollbarKind): void {
    const body = scrollbarBody(kind);
    const state = scrollbarState(kind);
    if (!body || body.scrollHeight <= body.clientHeight) {
        state.top = 0;
        state.height = 0;
        state.visible = false;
        return;
    }
    const thumbHeight = Math.min(body.clientHeight, Math.max(24, Math.round(body.clientHeight * body.clientHeight / body.scrollHeight)));
    state.height = thumbHeight;
    const maxScroll = body.scrollHeight - body.clientHeight;
    const maxTop = Math.max(1, body.clientHeight - thumbHeight);
    state.top = maxScroll > 0 ? Math.round((body.scrollTop / maxScroll) * maxTop) : 0;
}

function onBodyScroll(kind: ReviewScrollbarKind): void {
    measureScrollbar(kind);
    const state = scrollbarState(kind);
    if (state.height <= 0) {
        return;
    }
    state.visible = true;
    const existingTimer = scrollbarHideTimers[kind];
    if (existingTimer !== undefined) {
        window.clearTimeout(existingTimer);
    }
    scrollbarHideTimers[kind] = window.setTimeout(() => {
        state.visible = false;
        scrollbarHideTimers[kind] = undefined;
    }, SCROLLBAR_HIDE_DELAY);
}

function measureAllScrollbars(): void {
    measureScrollbar('list');
    measureScrollbar('detail');
}

function onWindowResize(): void {
    measureAllScrollbars();
}

const componentTarget = computed(() => Math.abs(detail.value?.event.amount ?? 0));
const componentTotal = computed(() => componentRows.value.reduce((sum, row) => sum + toCents(row.amount), 0));
const componentValid = computed(() => {
    if (componentRows.value.length === 0) {
        return false;
    }
    const everyValid = componentRows.value.every((row) => !!row.accountId && toCents(row.amount) > 0);
    return everyValid && componentTotal.value === componentTarget.value;
});
const candidateSectionTitle = computed(() => {
    if (detail.value?.resolutionKind === 'platformEvidence') {
        return tt('Candidate Platform Orders');
    }
    return tt('Candidate Original Entries');
});

const confirmType = ref<'keep' | 'fix' | null>(null);

const decisionText = computed<string>(() => {
    if (conflict.value.decision === 'fix') {
        return tt('Confirmed Entry');
    }
    if (conflict.value.decision === 'keep') {
        return tt('Keep Original Manual Entry');
    }
    return tt('Transactions with amount or account mismatch appear here');
});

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

function fileExtension(fileName: string): string {
    const index = fileName.lastIndexOf('.');
    if (index < 0 || index === fileName.length - 1) {
        return 'FILE';
    }
    return fileName.slice(index + 1).toUpperCase();
}

function handleResult(result: { ok: boolean; error?: string }): void {
    if (!result.ok) {
        store.errorMessage = result.error || '操作失败';
    }
}

function selectEvent(item: WorkspaceReviewTodo): void {
    void store.openReviewDetail(item.eventId);
}

function ensureSelection(force = false): void {
    if (store.reviewTab !== 1) {
        return;
    }
    const list = filteredTodos.value;
    if (list.length === 0) {
        if (store.reviewDetailEventId) {
            store.closeReviewDetail();
        }
        return;
    }
    const selectedVisible = !!store.reviewDetailEventId && list.some((item) => item.eventId === store.reviewDetailEventId);
    if (!force && selectedVisible) {
        return;
    }
    const first = list[0];
    if (!first) {
        return;
    }
    if (store.reviewDetailLoading && store.reviewDetailEventId === first.eventId) {
        return;
    }
    void store.openReviewDetail(first.eventId);
}

function doDecision(action: WorkspaceReviewAction): void {
    const value = detail.value;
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
            store.errorMessage = result.error || '操作失败';
        } else {
            ensureSelection();
        }
    });
}

function confirmEntry(): void {
    const value = detail.value;
    if (!value) {
        return;
    }
    store.resume(value.event.eventId).then((result) => {
        handleResult(result);
        if (result.ok) {
            ensureSelection();
        }
    });
}

function addComponentRow(): void {
    const accountId = detail.value?.accountOptions[0]?.accountId || '';
    componentRows.value.push({ accountId, amount: '' });
}

function removeComponentRow(index: number): void {
    if (componentRows.value.length > 1) {
        componentRows.value.splice(index, 1);
    }
}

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

function openNativeTransactions(): void {
    void router.push('/transaction/list');
}

watch(() => store.reviewDetail, (value) => {
    if (!value) {
        selectedCandidate.value = '';
        selectedAccount.value = '';
        componentRows.value = [];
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

watch(filteredTodos, (list) => {
    if (store.reviewTab !== 1) {
        return;
    }
    if (list.length === 0) {
        if (store.reviewDetailEventId) {
            store.closeReviewDetail();
        }
        return;
    }
    const selectedVisible = !!store.reviewDetailEventId && list.some((item) => item.eventId === store.reviewDetailEventId);
    if (!selectedVisible) {
        const first = list[0];
        if (first) {
            void store.openReviewDetail(first.eventId);
        }
    }
}, { immediate: true });

watch(() => store.reviewTab, (tab) => {
    if (tab === 1) {
        ensureSelection();
        void nextTick(measureAllScrollbars);
    }
});

watch([filteredTodos, detail], () => {
    void nextTick(measureAllScrollbars);
});

onMounted(() => {
    ensureSelection();
    void transactionCategoriesStore.loadAllCategories({ force: false });
    window.addEventListener('resize', onWindowResize);
    void nextTick(measureAllScrollbars);
});

onBeforeUnmount(() => {
    window.removeEventListener('resize', onWindowResize);
    const listTimer = scrollbarHideTimers.list;
    if (listTimer !== undefined) {
        window.clearTimeout(listTimer);
    }
    const detailTimer = scrollbarHideTimers.detail;
    if (detailTimer !== undefined) {
        window.clearTimeout(detailTimer);
    }
});
</script>

<style>
.review-center .review-toolbar {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 14px 16px 8px;
}

.review-center .review-toolbar-title {
    font-size: 18px;
    font-weight: 700;
    color: #3c342c;
}

.review-center .review-count-badge {
    display: inline-grid;
    place-items: center;
    min-width: 24px;
    height: 24px;
    padding: 0 8px;
    border-radius: 999px;
    background: #f8ecdf;
    color: #a9652f;
    font-size: 12px;
    font-weight: 700;
}

.review-center .review-toolbar-hint {
    font-size: 12.5px;
}

.review-center .review-filters {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    padding: 0 16px 12px;
}

.review-center .review-filter-controls {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    padding: 0 16px 12px;
}

.review-center .review-split {
    display: grid;
    grid-template-columns: minmax(0, 1.08fr) minmax(380px, .92fr);
    border-top: 1px solid rgba(54, 47, 42, .14);
    min-height: 520px;
    max-height: calc(100vh - 260px);
}

.review-center .review-list {
    min-width: 0;
    overflow-y: auto;
    border-right: 1px solid rgba(54, 47, 42, .14);
}

.review-center .review-empty {
    padding: 40px 20px;
    text-align: center;
    color: #706f80;
    font-size: 13px;
}

.review-center .review-item {
    display: grid;
    grid-template-columns: 88px minmax(0, 1fr) 150px;
    align-items: center;
    gap: 12px;
    padding: 11px 16px;
    border-bottom: 1px solid rgba(54, 47, 42, .08);
    cursor: pointer;
}

.review-center .review-item.selected {
    background: linear-gradient(90deg, #fdf4ea 0%, #fefaf6 100%);
    box-shadow: inset 3px 0 0 #c67e48;
}

.review-center .review-item.held {
    opacity: .78;
}

.review-center .review-item-date {
    font-size: 13px;
    color: #7c736a;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
}

.review-center .review-item-main {
    min-width: 0;
}

.review-center .review-item-name {
    font-size: 14px;
    font-weight: 600;
    color: #3e352e;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

.review-center .review-item-meta {
    display: flex;
    align-items: center;
    gap: 7px;
    margin-top: 4px;
    min-width: 0;
    font-size: 12px;
    color: #7c736a;
    white-space: nowrap;
}

.review-center .review-item-source {
    overflow: hidden;
    text-overflow: ellipsis;
}

.review-center .review-item-right {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 5px;
}

.review-center .review-item-amount {
    font-size: 14px;
    font-weight: 700;
    color: #3e352e;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
}

.review-center .review-item-amount.positive,
.review-center .review-detail-amount.positive {
    color: #2d7a3a;
}

.review-center .review-detail {
    min-width: 0;
    overflow-y: auto;
    padding: 18px 20px;
    display: flex;
    flex-direction: column;
}

.review-center .review-detail-empty {
    align-items: center;
    justify-content: center;
    color: #7c736a;
    font-size: 13px;
}

.review-center .review-detail-loading {
    flex: 1;
    display: grid;
    place-items: center;
}

.review-center .review-detail-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 14px;
}

.review-center .review-detail-heading {
    min-width: 0;
}

.review-center .review-detail-kicker {
    font-size: 12px;
    color: #9b9289;
    margin-bottom: 3px;
}

.review-center .review-detail-title {
    margin: 0 0 4px;
    font-size: 20px;
    font-weight: 700;
    color: #3c342c;
    line-height: 1.25;
}

.review-center .review-detail-amount {
    font-size: 20px;
    font-weight: 700;
    color: #3e352e;
    font-variant-numeric: tabular-nums;
}

.review-center .review-info-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px 18px;
    margin-top: 14px;
    padding: 12px 14px;
    border: 1px solid rgba(54, 47, 42, .14);
    border-radius: 10px;
    background: #fcfaf7;
}

.review-center .review-info-item.wide {
    grid-column: 1 / -1;
}

.review-center .review-info-label {
    font-size: 11.5px;
    color: #9b9289;
    margin-bottom: 2px;
}

.review-center .review-info-value {
    font-size: 13px;
    color: #40372f;
    line-height: 1.35;
    word-break: break-word;
}

.review-center .review-evidence-link {
    align-self: flex-start;
    margin-top: 6px;
    color: #a9652f;
    font-weight: 600;
}

.review-center .review-section-head {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 14px 0 8px;
}

.review-center .review-section-title {
    font-size: 14px;
    font-weight: 700;
    color: #3d342c;
}

.review-center .review-section-count {
    display: inline-grid;
    place-items: center;
    min-width: 21px;
    height: 21px;
    padding: 0 7px;
    border-radius: 999px;
    background: #f8ecdf;
    color: #a9652f;
    font-size: 11px;
    font-weight: 700;
}

.review-center .review-candidate,
.review-center .review-account-option {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 10px 12px;
    margin-bottom: 8px;
    border: 1px solid rgba(54, 47, 42, .14);
    border-radius: 10px;
    background: #fff;
    cursor: pointer;
}

.review-center .review-candidate.selected,
.review-center .review-account-option.selected {
    border-color: #c67e48;
    background: linear-gradient(180deg, #fff 0%, #fef9f3 100%);
    box-shadow: 0 0 0 2px rgba(198, 126, 72, .10);
}

.review-center .review-account-option {
    align-items: center;
}

.review-center .review-radio {
    width: 16px;
    height: 16px;
    margin-top: 2px;
    flex: 0 0 auto;
    accent-color: #c67e48;
}

.review-center .review-account-option .review-radio {
    margin-top: 0;
}

.review-center .review-candidate-main {
    flex: 1;
    min-width: 0;
}

.review-center .review-candidate-name {
    font-size: 13px;
    font-weight: 600;
    color: #3e352e;
    line-height: 1.35;
}

.review-center .review-candidate-meta {
    margin-top: 2px;
    font-size: 12px;
    color: #7c736a;
    line-height: 1.35;
    word-break: break-word;
}

.review-center .review-candidate-tags {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
    margin-top: 5px;
}

.review-center .review-tag {
    padding: 2px 6px;
    border-radius: 4px;
    background: #f5f2ed;
    color: #7c736a;
    font-size: 11px;
}

.review-center .review-candidate-amount {
    flex: 0 0 auto;
    font-size: 13px;
    font-weight: 700;
    color: #4a3f35;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
}

.review-center .review-account-name {
    font-size: 13px;
    font-weight: 600;
    color: #3e352e;
}

.review-center .review-component-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 120px 34px;
    align-items: center;
    gap: 8px;
    margin-bottom: 8px;
}

.review-center .review-component-total {
    margin: 4px 0 0;
}

.review-center .review-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: auto;
    padding-top: 14px;
    border-top: 1px solid rgba(54, 47, 42, .14);
    flex-wrap: wrap;
}

.v-card.review-evidence-dialog {
    display: flex;
    width: 800px;
    max-width: calc(100vw - 32px);
    max-height: calc(100vh - 64px);
    flex-direction: column;
    overflow: hidden;
    border: 1px solid rgba(54, 47, 42, .10) !important;
    border-radius: 20px !important;
    background: #fff !important;
    box-shadow:
        0 28px 80px rgba(44, 32, 22, .28),
        0 6px 18px rgba(44, 32, 22, .10) !important;
    color: #2f2a25;
}

.review-evidence-head {
    display: flex;
    flex: 0 0 auto;
    align-items: center;
    justify-content: space-between;
    gap: 18px;
    padding: 24px 26px 20px;
}

.review-evidence-title-row {
    display: flex;
    align-items: center;
    gap: 14px;
}

.review-evidence-title-icon {
    display: grid;
    width: 46px;
    height: 46px;
    flex: 0 0 auto;
    place-items: center;
    border: 1px solid #f0dcc5;
    border-radius: 14px;
    background: linear-gradient(135deg, #fdf3e7 0%, #f8ecdf 100%);
    color: #a9652f;
}

.review-evidence-title {
    margin: 0;
    color: #3c342c;
    font-size: 22px;
    font-weight: 800;
    letter-spacing: -.2px;
    line-height: 1.2;
}

.review-evidence-close-icon {
    display: grid;
    width: 34px;
    height: 34px;
    flex: 0 0 auto;
    place-items: center;
    padding: 0;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: #8b8177;
    cursor: default;
    font: inherit;
}

.review-evidence-body {
    flex: 1 1 auto;
    min-height: 0;
    padding: 0 26px 22px;
    overflow-y: auto;
}

.review-evidence-summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 18px;
    padding: 16px 18px;
    border: 1px solid rgba(54, 47, 42, .12);
    border-radius: 14px;
    background: linear-gradient(135deg, #fdfaf6 0%, #fff 100%);
}

.review-evidence-summary-label {
    margin-bottom: 4px;
    color: #9b9289;
    font-size: 11.5px;
}

.review-evidence-summary-name {
    color: #3c342c;
    font-size: 20px;
    font-weight: 800;
    letter-spacing: .2px;
    line-height: 1.2;
}

.review-evidence-summary-status {
    margin-top: 8px;
}

.review-evidence-status-chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 9px;
    border: 1px solid #cfe7d3;
    border-radius: 999px;
    background: #eaf6ec;
    color: #2d7a3a;
    font-size: 12px;
    font-weight: 700;
    line-height: 1.25;
}

.review-evidence-status-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: #2d7a3a;
}

.review-evidence-summary-right {
    flex: 0 0 auto;
    text-align: right;
}

.review-evidence-summary-amount {
    color: #3e352e;
    font-size: 26px;
    font-variant-numeric: tabular-nums;
    font-weight: 800;
    line-height: 1.1;
}

.review-evidence-summary-amount.review-evidence-positive {
    color: #2d7a3a;
}

.review-evidence-section {
    margin-top: 20px;
}

.review-evidence-section-title {
    display: flex;
    align-items: center;
    gap: 7px;
    margin-bottom: 10px;
    color: #7c736a;
    font-size: 12.5px;
    font-weight: 800;
    letter-spacing: .2px;
}

.review-evidence-section-title::before {
    width: 3px;
    height: 12px;
    border-radius: 2px;
    background: #c67e48;
    content: "";
}

.review-evidence-fields {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 14px 28px;
    padding: 16px 18px;
    border: 1px solid rgba(54, 47, 42, .12);
    border-radius: 14px;
    background: #fcfaf7;
}

.review-evidence-field {
    min-width: 0;
}

.review-evidence-field.wide {
    grid-column: 1 / -1;
}

.review-evidence-field-label {
    margin-bottom: 3px;
    color: #9b9289;
    font-size: 11.5px;
    line-height: 1.3;
}

.review-evidence-field-value {
    color: #40372f;
    font-size: 13.5px;
    font-weight: 550;
    line-height: 1.4;
    word-break: break-word;
}

.review-evidence-reason {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 13px 15px;
    border: 1px solid #f0d18f;
    border-radius: 14px;
    background: #fff7ea;
}

.review-evidence-reason-icon {
    display: grid;
    width: 28px;
    height: 28px;
    flex: 0 0 auto;
    place-items: center;
    border: 1px solid #f4dcb1;
    border-radius: 50%;
    background: #fff2dc;
    color: #a96500;
}

.review-evidence-reason-text {
    padding-top: 2px;
    color: #6b4a22;
    font-size: 13.5px;
    font-weight: 550;
    line-height: 1.55;
}

.review-evidence-file-card {
    display: flex;
    align-items: flex-start;
    gap: 13px;
    padding: 13px 15px;
    border: 1px solid rgba(54, 47, 42, .12);
    border-radius: 14px;
    background: #fcfaf7;
}

.review-evidence-file-icon {
    display: grid;
    width: 42px;
    height: 42px;
    flex: 0 0 auto;
    place-items: center;
    border: 1px solid #f0dcc5;
    border-radius: 12px;
    background: #f8ecdf;
    color: #a9652f;
}

.review-evidence-file-main {
    flex: 1 1 auto;
    min-width: 0;
}

.review-evidence-file-row {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 10px;
}

.review-evidence-file-row + .review-evidence-file-row {
    margin-top: 8px;
}

.review-evidence-file-name {
    flex: 1 1 auto;
    min-width: 0;
    color: #40372f;
    font-size: 13.5px;
    font-weight: 650;
    line-height: 1.45;
    word-break: break-word;
}

.review-evidence-file-type {
    flex: 0 0 auto;
    padding: 4px 8px;
    border: 1px solid rgba(54, 47, 42, .14);
    border-radius: 999px;
    background: #fff;
    color: #7c736a;
    font-size: 11px;
    font-weight: 800;
    letter-spacing: .4px;
}

.review-evidence-file-meta {
    margin-top: 4px;
    color: #9b9289;
    font-size: 11.5px;
    line-height: 1.35;
}

.review-evidence-footer {
    display: flex;
    flex: 0 0 auto;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 14px 26px 18px;
    border-top: 1px solid rgba(54, 47, 42, .10);
    background: #fff;
}

.review-evidence-readonly {
    display: flex;
    align-items: center;
    gap: 6px;
    color: #9b9289;
    font-size: 11.5px;
}

.review-evidence-close-btn {
    height: 38px;
    padding: 0 22px;
    border: 1px solid rgba(54, 47, 42, .23);
    border-radius: 8px;
    background: #fff;
    color: #4e433a;
    cursor: default;
    font: inherit;
    font-size: 13.5px;
    font-weight: 700;
}

/* 待核中心：按已确认效果图还原内容区样式，并在桌面端保持一屏、双栏独立滚动。 */
.reconciliation-workspace--review .review-center {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
}

.reconciliation-workspace--review .review-center .recon-title {
    flex: 0 0 auto;
    align-items: flex-start;
    margin-bottom: 10px;
}

.reconciliation-workspace--review .review-center .recon-title h1 {
    margin: 0 0 4px;
    font-size: 30px;
    line-height: 1.15;
    font-weight: 800;
    letter-spacing: -.3px;
    color: #3c342c;
}

.reconciliation-workspace--review .review-center .recon-title .recon-muted {
    font-size: 14px;
    color: #7c736a;
}

.reconciliation-workspace--review .review-center > .v-tabs {
    flex: 0 0 auto;
    margin-bottom: 10px;
}

.reconciliation-workspace--review .review-center > .v-tabs .v-tab {
    font-size: 15px;
    font-weight: 600;
    letter-spacing: 0;
}

.reconciliation-workspace--review .review-center .review-pending-card {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    border-radius: 14px;
    background: #fff !important;
    border: 1px solid rgba(54, 47, 42, .14) !important;
    box-shadow: 0 8px 28px rgba(68, 48, 34, .07), 0 1px 3px rgba(68, 48, 34, .05) !important;
}

.reconciliation-workspace--review .review-center .review-toolbar {
    flex: 0 0 auto;
    padding: 14px 20px 8px;
    gap: 10px;
}

.reconciliation-workspace--review .review-center .review-toolbar-title {
    font-size: 18px;
    font-weight: 800;
    color: #40372f;
}

.reconciliation-workspace--review .review-center .review-filters {
    flex: 0 0 auto;
    padding: 0 20px 10px;
    gap: 7px;
}

.reconciliation-workspace--review .review-center .review-filter-controls {
    flex: 0 0 auto;
    padding: 0 20px 10px;
    gap: 8px;
}

.reconciliation-workspace--review .review-center .review-split {
    flex: 1 1 auto;
    min-height: 0;
    max-height: none;
    grid-template-rows: minmax(0, 1fr);
    overflow: hidden;
}

.reconciliation-workspace--review .review-center .review-list {
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
}

.reconciliation-workspace--review .review-center .list-head {
    flex: 0 0 auto;
    display: grid;
    grid-template-columns: 88px minmax(0, 1fr) 108px;
    gap: 12px;
    padding: 10px 16px 10px 18px;
    border-bottom: 1px solid rgba(54, 47, 42, .14);
    background: #fcfaf7;
    color: #8b8177;
    font-size: 12px;
    font-weight: 700;
}

.reconciliation-workspace--review .review-center .list-head span:last-child {
    text-align: right;
}

.reconciliation-workspace--review .review-center .review-list-body {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    width: 100%;
    scrollbar-width: none;
    -ms-overflow-style: none;
}

.reconciliation-workspace--review .review-center .review-list-scroll,
.reconciliation-workspace--review .review-center .review-detail-scroll {
    flex: 1 1 auto;
    min-height: 0;
    position: relative;
    display: flex;
}

.reconciliation-workspace--review .review-center .review-list-body::-webkit-scrollbar,
.reconciliation-workspace--review .review-center .review-detail-body::-webkit-scrollbar {
    display: none;
    width: 0;
    height: 0;
}

.reconciliation-workspace--review .review-center .review-item {
    grid-template-columns: 88px minmax(0, 1fr) 108px;
    padding: 12px 16px 12px 18px;
}

.reconciliation-workspace--review .review-center .review-item-name {
    font-size: 14.5px;
    font-weight: 650;
    line-height: 1.3;
}

.reconciliation-workspace--review .review-center .review-item-right {
    flex-direction: row;
    align-items: center;
    justify-content: flex-end;
}

.reconciliation-workspace--review .review-center .review-item-amount {
    font-size: 15px;
    font-weight: 800;
}

.reconciliation-workspace--review .review-center .review-detail {
    min-height: 0;
    overflow: hidden;
    padding: 18px 20px 16px;
}

.reconciliation-workspace--review .review-center .review-detail-body {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    padding-right: 6px;
    scrollbar-width: none;
    -ms-overflow-style: none;
}

.reconciliation-workspace--review .review-center .review-actions {
    flex: 0 0 auto;
    margin-top: 0;
    padding-top: 12px;
    background: #fff;
}

.reconciliation-workspace--review .review-center .review-toolbar-hint {
    font-size: 12.5px;
    color: #7c736a;
}

.reconciliation-workspace--review .review-center .review-filter-chip {
    height: 28px !important;
    min-height: 28px;
    border-radius: 999px !important;
    font-size: 12px !important;
    font-weight: 600;
    letter-spacing: 0;
}

.reconciliation-workspace--review .review-center .review-filter-chip .v-chip__content {
    padding: 0 10px;
}

.reconciliation-workspace--review .review-center .review-filter-chip--active {
    font-weight: 800;
}

.reconciliation-workspace--review .review-center .review-item-meta .v-chip {
    height: 20px !important;
    min-height: 20px;
    border-radius: 4px !important;
    font-size: 11px !important;
    font-weight: 600;
    letter-spacing: 0;
}

.reconciliation-workspace--review .review-center .review-item-meta .v-chip .v-chip__content {
    padding: 0 7px;
}

.reconciliation-workspace--review .review-center .review-detail-status {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 5px 9px;
    border: 1px solid #f0d18f;
    border-radius: 6px;
    background: #fff2dc;
    color: #a96500;
    font-size: 12px;
    font-weight: 700;
    white-space: nowrap;
}

.reconciliation-workspace--review .review-center .review-detail-status::before {
    content: "";
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: #d59a32;
}

.reconciliation-workspace--review .review-center .review-detail-status--held {
    border-color: rgba(54, 47, 42, .16);
    background: #f5f2ed;
    color: #7c736a;
}

.reconciliation-workspace--review .review-center .review-detail-status--held::before {
    background: #a39a90;
}

.reconciliation-workspace--review .review-center .review-detail-status--info {
    border-color: #c7d7ec;
    background: #eef4fc;
    color: #3a6ea5;
}

.reconciliation-workspace--review .review-center .review-detail-status--info::before {
    background: #5d8dc4;
}

.reconciliation-workspace--review .review-center .review-filter-controls .v-field {
    height: 32px;
    min-height: 32px;
    border-radius: 6px !important;
    font-size: 12.5px;
}

.reconciliation-workspace--review .review-center .review-filter-controls .v-field__input {
    min-height: 32px;
    padding-top: 0;
    padding-bottom: 0;
    font-size: 12.5px;
}

.reconciliation-workspace--review .review-center .review-filter-controls .v-field__append-inner {
    padding-top: 0;
    padding-bottom: 0;
}

.reconciliation-workspace--review .review-center .review-info-grid {
    gap: 12px 20px;
    margin-top: 16px;
    padding: 14px 16px;
}

.reconciliation-workspace--review .review-center .review-info-label {
    margin-bottom: 3px;
}

.reconciliation-workspace--review .review-center .review-info-value {
    font-size: 13.5px;
    font-weight: 550;
}

.reconciliation-workspace--review .review-center .review-evidence-link {
    height: auto;
    min-height: 0;
    margin-top: 9px;
    padding: 0 4px;
    font-size: 12.5px;
    font-weight: 650;
    letter-spacing: 0;
    text-transform: none;
    color: #a9652f !important;
}

.reconciliation-workspace--review .review-center .review-evidence-link .v-icon {
    width: 15px;
    height: 15px;
    font-size: 15px;
    margin-right: 5px;
}

.reconciliation-workspace--review .review-center .review-actions .v-btn {
    height: 38px;
    min-height: 38px;
    border-radius: 7px;
    font-size: 13.5px;
    font-weight: 600;
    letter-spacing: 0;
    text-transform: none;
}

.reconciliation-workspace--review .review-center .review-actions .review-action-muted {
    padding-right: 8px;
    padding-left: 8px;
    color: #7c736a !important;
}

.reconciliation-workspace--review .review-center .review-actions .review-action-neutral {
    color: #4e433a !important;
    border-color: rgba(54, 47, 42, .23) !important;
    background: #fff !important;
    font-weight: 700 !important;
}

.reconciliation-workspace--review .review-center .review-actions .review-action-primary {
    font-weight: 700 !important;
    box-shadow: 0 2px 8px rgba(198, 126, 72, .22);
}

.reconciliation-workspace--review .review-center .review-scrollbar-wrapper {
    position: absolute;
    z-index: 2;
    top: 2px;
    right: 1px;
    bottom: 2px;
    width: 8px;
    opacity: 0;
    pointer-events: none;
    transition: opacity .18s ease;
}

.reconciliation-workspace--review .review-center .review-scrollbar-wrapper.visible {
    opacity: 1;
}

.reconciliation-workspace--review .review-center .review-scrollbar-thumb {
    position: absolute;
    left: 1px;
    width: 6px;
    min-height: 24px;
    border-radius: 999px;
    background: #c9b9a8;
}

.reconciliation-workspace--review .review-center > .v-tabs {
    border-bottom: 1px solid rgba(54, 47, 42, .14);
}

.reconciliation-workspace--review .review-center > .v-tabs .v-tab {
    border-radius: 0;
    color: #5f564d !important;
}

.reconciliation-workspace--review .review-center > .v-tabs .v-tab--selected {
    color: #a9652f !important;
    font-weight: 800;
}

.reconciliation-workspace--review .review-center .review-filter-chip {
    border: 1px solid rgba(54, 47, 42, .14) !important;
    background: #fff !important;
    color: #62584f !important;
    box-shadow: none !important;
}

.reconciliation-workspace--review .review-center .review-filter-chip--active {
    border-color: #e7c8a8 !important;
    background: #f8ecdf !important;
    color: #a9652f !important;
}

.reconciliation-workspace--review .review-center .review-filter-count {
    margin-left: 4px;
    color: #8b8177;
    font-weight: 800;
}

.reconciliation-workspace--review .review-center .review-filter-chip--active .review-filter-count {
    color: #a9652f;
}

.reconciliation-workspace--review .review-center .review-reason-chip {
    background: #fff2dc !important;
    color: #a96500 !important;
}

.reconciliation-workspace--review .review-center .review-reason-chip .v-chip__underlay {
    opacity: 0 !important;
}

.reconciliation-workspace--review .review-center .review-reason-chip--neutral {
    background: #f3efea !important;
    color: #7c736a !important;
}

.reconciliation-workspace--review .review-center .review-filter-controls .v-field {
    background: #fff !important;
}

.reconciliation-workspace--review .review-center .review-filter-controls .v-field__outline__start,
.reconciliation-workspace--review .review-center .review-filter-controls .v-field__outline__notch,
.reconciliation-workspace--review .review-center .review-filter-controls .v-field__outline__end {
    border-color: rgba(54, 47, 42, .14) !important;
    color: rgba(54, 47, 42, .14) !important;
    opacity: 1 !important;
}

.reconciliation-workspace--review .review-center .review-filter-controls .v-field--focused .v-field__outline__start,
.reconciliation-workspace--review .review-center .review-filter-controls .v-field--focused .v-field__outline__notch,
.reconciliation-workspace--review .review-center .review-filter-controls .v-field--focused .v-field__outline__end {
    border-color: #c67e48 !important;
    color: #c67e48 !important;
}

.reconciliation-workspace--review .review-center .review-filter-controls .v-field__input {
    color: #40372f !important;
}

.reconciliation-workspace--review .review-center .review-filter-controls input::placeholder {
    color: #a39a90 !important;
    opacity: 1;
}

.layout-wrapper.layout-nav-type-vertical:has(.review-center) {
    background:
        radial-gradient(circle at 90% 6%, rgba(198, 126, 72, .08), transparent 360px),
        linear-gradient(145deg, #f8f6f2 0%, #f5f2ec 100%) !important;
}
</style>
