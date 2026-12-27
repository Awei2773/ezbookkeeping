<template>
    <div v-if="view">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Transactions') }}</h1>
                <div class="recon-muted">{{ tt('View income, expense and transfers by account') }}</div>
            </div>
            <v-spacer />
            <v-btn color="primary" variant="flat" @click="store.go('import')">{{ tt('Multi-source Import') }}</v-btn>
        </div>

        <v-alert v-if="view.batches.length === 0" type="info" variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ tt('Import Statements First') }}</div>
            <div class="recon-muted mb-2">{{ tt('Import Statements To Start') }}</div>
            <v-btn size="small" color="primary" variant="tonal" @click="store.go('import')">{{ tt('Multi-source Import') }}</v-btn>
        </v-alert>
        <v-alert v-else-if="view.pending" type="warning" variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ tt('One Expense Needs Review') }}</div>
            <div class="recon-muted mb-2">{{ tt('Bookstore manual entry and Alipay bill differ by 2 yuan') }}</div>
            <v-btn size="small" color="primary" variant="tonal" @click="openConflict"> {{ tt('Review This Entry') }}</v-btn>
        </v-alert>
        <v-alert v-else type="success" variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ tt('View Accounts and Balances') }}</div>
            <div class="recon-muted mb-2">{{ tt('Check statement coverage and verify closing balance') }}</div>
            <v-btn size="small" color="primary" variant="tonal" @click="store.go('accounts')">{{ tt('View Accounts') }}</v-btn>
        </v-alert>

        <div class="d-flex flex-wrap align-center ga-2 mb-2">
            <v-btn-toggle v-model="store.month" density="compact" variant="outlined" divided>
                <v-btn :value="currentMonth">{{ currentMonth }} {{ tt('Month') }}</v-btn>
                <v-btn :value="nextMonth">{{ nextMonth }} {{ tt('Month') }}</v-btn>
            </v-btn-toggle>
            <v-select class="ms-2" density="compact" hide-details variant="outlined" style="max-width: 220px;"
                      :label="tt('Filter by Account')"
                      :items="accountOptions" item-title="name" item-value="index"
                      v-model="store.filterAccount" />
        </div>

        <div class="recon-tools">
            <v-btn size="small" variant="outlined" @click="store.eventMode = !store.eventMode">
                {{ store.eventMode ? tt('View By Transaction') : tt('Merge Into Business Events') }}
            </v-btn>
            <v-select density="compact" hide-details variant="outlined" style="max-width: 150px;" :label="tt('Channel')"
                      clearable :items="channelOptions" item-title="title" item-value="value" v-model="store.channelFilter" />
            <v-select density="compact" hide-details variant="outlined" style="max-width: 170px;" :label="tt('Verify Status')"
                      clearable :items="verifyOptions" item-title="title" item-value="value" v-model="store.verifyFilter" />
            <v-select density="compact" hide-details variant="outlined" style="max-width: 130px;" :label="tt('Source')"
                      clearable :items="sourceOptions" v-model="store.sourceFilter" />
            <v-select density="compact" hide-details variant="outlined" style="max-width: 130px;" :label="tt('Category')"
                      clearable :items="categoryOptions" v-model="store.categoryFilter" />
            <v-select density="compact" hide-details variant="outlined" style="max-width: 130px;" :label="tt('Batch')"
                      clearable :items="batchOptions" v-model="store.batchFilter" />
            <v-btn size="small" variant="text" @click="store.clearFilters()">{{ tt('Clear') }}</v-btn>
        </div>

        <div class="recon-metrics">
            <div class="recon-metric">
                <div class="recon-muted">{{ tt('Net Expense') }}</div>
                <div class="num recon-red">{{ formatMoney(netExpense) }}</div>
                <div class="recon-muted">{{ tt('Refunds Deducted') }}</div>
            </div>
            <div class="recon-metric">
                <div class="recon-muted">{{ tt('Investment Transfer') }}</div>
                <div class="num">{{ formatMoney(investTransfer) }}</div>
                <div class="recon-muted">{{ tt('Not Included In Expense') }}</div>
            </div>
            <div class="recon-metric">
                <div class="recon-muted">{{ store.eventMode ? tt('Business Events') : tt('Transaction Count') }}</div>
                <div class="num">{{ filteredRows.length }}</div>
                <div class="recon-muted">{{ tt('Current Filter') }}</div>
            </div>
        </div>

        <v-card variant="outlined">
            <v-card-text>
                <div v-if="filteredRows.length === 0" class="recon-muted pa-2">{{ tt('No Posted Records In This Account This Month') }}</div>
                <div class="recon-row cursor-pointer" :key="r.id" v-for="r in filteredRows" @click="showDetail(r.id)">
                    <div>
                        <div class="font-weight-medium">{{ formatDay(r.date) }} {{ r.title }}</div>
                        <div class="recon-muted">
                            {{ r.category }} · {{ r.id === 'f' ? tt('CMB to TianTian Fund') : (r.id === 'both' ? tt('Savings + WeChat') : r.accountName) }}
                        </div>
                    </div>
                    <div class="text-right">
                        <div class="recon-amount" :class="r.kind === '转账' ? '' : (r.amount > 0 ? 'recon-green' : 'recon-red')">
                            {{ r.kind === '转账' ? formatMoney(8000) : formatSigned(r.amount) }}
                        </div>
                        <div class="recon-muted">{{ r.id === 'b' && view.pending ? tt('Pending Review') : r.source }}</div>
                    </div>
                </div>
            </v-card-text>
        </v-card>

        <!-- 交易详情 -->
        <v-dialog v-model="detailOpen" max-width="520">
            <v-card v-if="detailRow">
                <v-card-title class="d-flex align-center">
                    <span>{{ tt('Transaction Details') }}</span>
                    <v-spacer />
                    <v-btn variant="text" size="small" @click="detailOpen = false">{{ tt('Close') }}</v-btn>
                </v-card-title>
                <v-card-text v-if="detailRow.id === 'both'">
                    <div class="recon-row"><div>{{ tt('Actual Payment') }}</div><div class="recon-amount">{{ formatMoney(7500) }}</div></div>
                    <div class="recon-row" v-for="r in combinationRows" :key="r.id">
                        <div>{{ r.title }} · {{ r.accountName }}</div>
                        <div class="recon-amount">{{ formatSigned(r.amount) }}</div>
                    </div>
                </v-card-text>
                <v-card-text v-else>
                    <div class="recon-row"><div>{{ detailRow.title }}</div><div class="recon-amount">{{ formatSigned(detailRow.amount) }}</div></div>
                    <div class="recon-row"><div>{{ tt('Account') }}</div><div>{{ detailRow.accountName }}</div></div>
                    <div class="recon-row" v-if="detailRow.id === 'f'"><div>{{ tt('Destination Account') }}</div><div>{{ tt('TianTian Fund') }}</div></div>
                    <div class="recon-row"><div>{{ tt('Source') }}</div><div>{{ detailRow.source }}</div></div>
                    <div class="recon-muted my-2">{{ detailRow.description }}</div>
                    <div class="recon-row"><div>{{ tt('Main Category') }}</div><div>{{ detailRow.category }}</div></div>
                    <div class="recon-row"><div>{{ tt('Category Basis') }}</div><div>{{ detailRow.categoryEdited ? tt('Manual Assignment') : tt('Sample Ledger or Source Mapping') }}</div></div>
                    <div class="recon-row"><div>{{ tt('Processing History') }}</div><div>{{ processingText(detailRow) }}</div></div>
                    <div class="recon-row"><div>{{ tt('Record Number') }}</div><div>{{ detailRow.id.toUpperCase() }} · {{ detailRow.sourceBatch }}</div></div>
                    <div class="recon-muted mt-2" v-if="ruleEnabled(detailRow)">{{ tt('Same Merchant Rule Enabled') }}</div>
                    <div class="recon-tools mt-2">
                        <v-btn v-if="detailRow.id === 'f'" color="primary" variant="tonal" @click="detailOpen = false; store.investTab = 0; store.go('invest')">{{ tt('View Investment Review') }}</v-btn>
                        <v-btn v-if="detailRow.id === 'b' && view.pending" color="primary" variant="tonal" @click="openConflict">{{ tt('Handle Difference') }}</v-btn>
                        <v-btn v-if="detailRow.editableCategory" variant="outlined" @click="openCategory(detailRow)">{{ tt('Edit Category') }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>
        </v-dialog>

        <!-- 修改分类 -->
        <v-dialog v-model="categoryOpen" max-width="420">
            <v-card v-if="categoryRow">
                <v-card-title>{{ tt('Edit Main Category') }}</v-card-title>
                <v-card-text>
                    <p class="mb-2">{{ categoryRow.title }} · {{ ['c', 'w'].includes(categoryRow.id) ? tt('Sync Combo Components And Linked Refund') : tt('Edit This Transaction Only') }}</p>
                    <v-select density="compact" variant="outlined" :items="CATEGORIES" :label="tt('Category')" v-model="categoryValue" />
                    <v-checkbox density="compact" hide-details :label="tt('Use This Category For Same Merchant In Future')" v-model="categoryRule" />
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="categoryOpen = false">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="saveCategory">{{ tt('Save Category') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import {
    categoryEditTargetIds,
    filterWorkspaceRows,
    formatDay,
    formatMoney,
    formatSigned,
    nextMonthOf,
    sumAmount,
} from '@/lib/reconciliationWorkspace.ts';
import type { WorkspaceRow } from '@/models/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const currentMonth = computed<number>(() => store.meta?.month || 3);
const nextMonth = computed<number>(() => nextMonthOf(store.meta?.year || new Date().getFullYear(), currentMonth.value).month);

const CATEGORIES = ['日用', '餐饮', '学习', '出行', '待分类'];

const view = computed(() => store.view);

const accountOptions = computed(() => [
    { index: -1, name: tt('All Accounts') },
    ...(store.meta?.accounts.map((a) => ({ index: a.index, name: a.name })) ?? []),
]);

const channelOptions = [
    { value: 'wechat', title: '微信支付' },
    { value: 'alipay', title: '支付宝' },
    { value: 'bank', title: '银行直连' },
    { value: 'manual', title: '手记' },
];

const verifyOptions = [
    { value: 'pending', title: '金额待核' },
    { value: 'voucher', title: '已关联凭证' },
    { value: 'manual', title: '仅手记' },
];

const sourceOptions = ['微信', '招行', '支付宝', '信用卡', '手工'];
const categoryOptions = computed(() => [...new Set(store.view?.rows.map((r) => r.category) ?? [])]);
const batchOptions = computed(() => store.view?.batches.map((b) => `批次 #${b.seq}`) ?? []);

const aprilRow: WorkspaceRow = {
    id: 'a', date: 2, title: '社区超市', accountIndex: 0, accountName: '招行储蓄卡', amount: -3000,
    category: '日用', source: '手工记录', description: '期后消费，仅影响 4 月及当前余额。', kind: '支出',
    channel: 'manual', verify: 'manual', sourceBatch: '手记', batchSeq: null, categoryEdited: false,
    editableCategory: false, eventId: -1,
};

const ledgerRows = computed<WorkspaceRow[]>(() => {
    if (store.month === currentMonth.value) {
        return store.view?.rows ?? [];
    }
    return [aprilRow];
});

const filteredRows = computed<WorkspaceRow[]>(() => {
    const rows = filterWorkspaceRows(ledgerRows.value, {
        accountIndex: store.filterAccount,
        channel: store.channelFilter,
        verify: store.verifyFilter,
        source: store.sourceFilter,
        category: store.categoryFilter,
        batch: store.batchFilter,
        eventMode: store.eventMode,
    });
    return rows.slice().reverse();
});

const netExpense = computed<number>(() => -sumAmount(filteredRows.value.filter((r) => r.kind !== '转账')));
const investTransfer = computed<number>(() => (filteredRows.value.some((r) => r.id === 'f') ? 8000 : 0));

const detailOpen = ref<boolean>(false);
const detailId = ref<string>('');

const detailRow = computed<WorkspaceRow | null>(() => {
    if (detailId.value === 'both') {
        return {
            id: 'both', date: 6, title: '组合支付 · 一次消费', accountIndex: 0, accountName: '招行储蓄卡',
            amount: -7500, category: '日用', source: '两笔出资', description: '订单实付 75 元。', kind: '支出',
            channel: 'wechat', verify: 'voucher', sourceBatch: '手记', batchSeq: null, categoryEdited: false,
            editableCategory: false, eventId: 0,
        };
    }
    return ledgerRows.value.find((r) => r.id === detailId.value) ?? null;
});

const combinationRows = computed<WorkspaceRow[]>(() => ledgerRows.value.filter((r) => ['c', 'w'].includes(r.id)));

function showDetail(id: string): void {
    detailId.value = id;
    detailOpen.value = true;
}

function openConflict(): void {
    detailOpen.value = false;
    store.reviewTab = 0;
    store.go('review');
}

function ruleEnabled(row: WorkspaceRow): boolean {
    return !!store.view?.settings.rules.some((r) => r.merchant === row.title);
}

function processingText(row: WorkspaceRow): string {
    if (row.categoryEdited) {
        return tt('Category Edited');
    }
    if (row.id === 'l' && view.value?.batches.some((b) => b.doneEvents.some((e) => e.index === 3))) {
        return tt('Keep Original Note And Only Add Evidence');
    }
    if (row.id === 'b' && store.view?.review.conflict.decision) {
        return tt('Manually Decided');
    }
    return row.sourceBatch === '手记' ? tt('Manual Entry') : tt('Confirmed Entry');
}

const categoryOpen = ref<boolean>(false);
const categoryRow = ref<WorkspaceRow | null>(null);
const categoryValue = ref<string>('餐饮');
const categoryRule = ref<boolean>(false);

function openCategory(row: WorkspaceRow): void {
    categoryRow.value = row;
    categoryValue.value = row.category;
    categoryRule.value = false;
    detailOpen.value = false;
    categoryOpen.value = true;
}

function saveCategory(): void {
    if (!categoryRow.value) {
        return;
    }
    const row = categoryRow.value;
    store.editCategory(categoryEditTargetIds(row.id), categoryValue.value, categoryRule.value ? row.title : undefined).then((result) => {
        if (!result.ok) {
            store.errorMessage = result.error || '操作失败';
        }
        categoryOpen.value = false;
    });
}
</script>
