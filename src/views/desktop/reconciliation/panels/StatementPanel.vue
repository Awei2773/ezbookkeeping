<template>
    <div v-if="view && st && meta && account">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Account Statement') }}</h1>
                <div class="recon-muted">
                    {{ account.name }} / {{ meta.period }}
                    <span v-if="st.isLiability"> / {{ tt('Positive Amounts Are Debt') }}</span>
                </div>
            </div>
            <v-spacer />
            <v-btn variant="text" @click="store.go('accounts')">{{ tt('Back To Accounts') }}</v-btn>
        </div>

        <div class="recon-metrics">
            <div class="recon-metric">
                <div class="recon-muted">{{ st.isLiability ? tt('Opening Debt') : tt('Opening Balance') }}</div>
                <div class="num">{{ formatMoney(openingDisplay) }}</div>
                <div class="recon-muted">{{ openingNote }}</div>
            </div>
            <div class="recon-metric">
                <div class="recon-muted">{{ tt('Closing Voucher') }}</div>
                <div class="num">{{ formatMoney(st.anchor) }}</div>
                <div class="recon-muted">{{ endDateLabel }} {{ tt('End Of Day') }}</div>
            </div>
            <div class="recon-metric">
                <div class="recon-muted">{{ tt('Ledger Closing') }}</div>
                <div class="num">{{ formatMoney(st.end) }}</div>
                <div class="recon-muted">{{ st.end == null ? tt('Baseline Not Confirmed') : `${tt('Current')} ${formatMoney(st.current)}` }}</div>
            </div>
        </div>

        <!-- 根据 actionKey 显示下一步阻断 / 可执行动作 -->
        <v-alert :type="st.actionKey === 'match' ? 'success' : (st.actionKey === 'delta' || st.actionKey === 'blocked' ? 'error' : 'warning')"
                 variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ actionTitle }}</div>
            <div class="recon-muted mb-2">{{ actionHint }}</div>
            <v-btn size="small" color="primary" variant="tonal" @click="handleAction">{{ actionButton }}</v-btn>
        </v-alert>

        <div class="recon-tools">
            <v-btn variant="outlined" @click="historyOpen = true">{{ tt('Adjust History') }}</v-btn>
        </div>

        <v-card variant="outlined" class="mb-3">
            <v-card-title>{{ tt('Balance Check') }}
                <v-chip size="x-small" class="ms-2" :color="ACCOUNT_STATUS_COLOR[account.statusKey]">{{ tt(ACCOUNT_STATUS_TEXT_KEY[account.statusKey]) }}</v-chip>
            </v-card-title>
            <v-card-text>
                <div v-if="st.calc != null" class="mb-2 pa-3" style="background: #f6f5fa; border-radius: 8px;">
                    <div class="recon-muted">
                        <span v-if="st.gaps.length > 0">{{ tt('Continuous Range Starts At') }} {{ formatDaySlash(meta.month, st.cut) }} · </span>
                        {{ st.isLiability ? tt('Closing Debt Minus New Debt Plus Refund') : tt('Closing Voucher Minus Inflow Plus Outflow') }}
                    </div>
                    <div class="font-weight-medium" style="font-size: 16px;">
                        {{ formatMoney(st.anchor) }} − {{ formatMoney(st.plus) }} + {{ formatMoney(st.minus) }} = {{ formatMoney(st.calc) }}
                    </div>
                </div>
                <div class="recon-row"><div>{{ tt('Full Month Posted Net Change') }}</div><div class="recon-amount">{{ formatSigned(st.net) }}</div></div>
                <div class="recon-row">
                    <div>{{ tt('Voucher Covers Through Period End') }}</div>
                    <v-btn size="small" variant="text" @click="openAnchor">{{ st.anchor == null ? tt('Enter Closing Voucher') : tt('Modify Closing Voucher') }}</v-btn>
                </div>
                <coverage-track :gaps="st.gaps" :month="meta.month" :day-count="daysInMonth(meta.year, meta.month)" show-labels class="mt-2" />
                <v-btn variant="text" @click="store.go('coverage')">{{ tt('View Coverage By Source') }}</v-btn>
            </v-card-text>
        </v-card>

        <v-card variant="outlined" class="mb-3">
            <v-card-title>{{ tt('Period Transactions') }} · {{ st.rows.length }} {{ tt('Rows') }}</v-card-title>
            <v-card-text>
                <div v-if="st.rows.length === 0" class="recon-muted">{{ tt('No Posted Details') }}</div>
                <div class="recon-row" v-for="r in st.rows" :key="r.id">
                    <div>
                        <div class="font-weight-medium">{{ formatDay(r.date) }} {{ r.title }}</div>
                        <div class="recon-muted">{{ r.kind }}</div>
                    </div>
                    <div class="text-right">
                        <div class="recon-amount">{{ formatSigned(changeAmount(r)) }}</div>
                        <div class="recon-muted">{{ tt('After') }} {{ formatMoney(r.runningBalance) }}</div>
                    </div>
                </div>
            </v-card-text>
        </v-card>

        <v-card variant="outlined" class="mb-3" v-if="store.accountIndex === 0">
            <v-card-title>{{ tt('Post Period Changes') }}</v-card-title>
            <v-card-text>
                <div class="recon-row"><div>{{ nextMonthDateLabel }} {{ tt('Community Supermarket') }}</div><div class="recon-amount">-¥30.00</div></div>
                <div class="recon-row"><div>{{ tt('Current Balance') }}</div><div class="recon-amount">{{ formatMoney(st.current) }}</div></div>
            </v-card-text>
        </v-card>

        <v-btn variant="outlined" @click="viewAccountTransactions">{{ tt('View Transactions Of This Account') }}</v-btn>

        <!-- 录入期末凭证 -->
        <v-dialog v-model="anchorOpen" max-width="420">
            <v-card>
                <v-card-title>{{ tt('Enter Closing Voucher') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row"><div>{{ account.name }}</div><div>{{ endDateLabel }} {{ tt('End Of Day') }}</div></div>
                    <p class="mb-2">{{ st.isLiability ? tt('Use Total Debt, Not Available Credit') : tt('Enter the balance of the bank or wallet at that time') }}</p>
                    <v-text-field density="compact" variant="outlined" :label="tt('CNY Amount Yuan')" inputmode="decimal" v-model="anchorInput" />
                    <div class="recon-red" v-if="anchorError">{{ anchorError }}</div>
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="anchorOpen = false">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="saveAnchor">{{ tt('Save Voucher') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>

        <!-- 预览期初调整 -->
        <v-dialog v-model="baselineOpen" max-width="460">
            <v-card v-if="baselinePreview">
                <v-card-title>{{ tt('Preview Opening Adjustment') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row"><div>{{ startDateLabel }} {{ tt('Baseline') }}</div><div>{{ formatMoney(baselinePreview.base) }} → {{ formatMoney(baselinePreview.suggestion) }}</div></div>
                    <div class="recon-row"><div>{{ tt('Affected Rows') }}</div><div>{{ baselinePreview.affectedRows }} {{ tt('Rows') }}</div></div>
                    <div class="recon-row"><div>{{ tt('Baseline Difference') }}</div><div>{{ baselinePreview.base == null ? tt('First Setting') : formatSigned(baselinePreview.suggestion - baselinePreview.base) }}</div></div>
                    <div class="recon-row"><div>{{ endDateLabel }} {{ tt('Closing') }}</div><div>{{ formatMoney(baselinePreview.anchor) }}</div></div>
                    <div class="recon-row"><div>{{ nextMonthDateLabel }} {{ tt('Current Value') }}</div><div>{{ formatMoney(baselinePreview.current) }} → {{ formatMoney(baselinePreview.anchor! - (store.accountIndex === 0 ? 3000 : 0)) }}</div></div>
                    <p class="recon-muted mt-2">{{ tt('Demo account starts in March; opening change is not income or expense and does not replace independent voucher verification') }}</p>
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="baselineOpen = false">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="confirmBaseline">{{ baselinePreview.base == null ? tt('Confirm Set Opening') : tt('Confirm Replace Opening') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>

        <!-- 核查期末差异 -->
        <v-dialog v-model="compareOpen" max-width="420">
            <v-card>
                <v-card-title>{{ tt('Investigate Closing Difference') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row"><div>{{ tt('Ledger Closing') }}</div><div>{{ formatMoney(st.end) }}</div></div>
                    <div class="recon-row"><div>{{ tt('Voucher Closing') }}</div><div>{{ formatMoney(st.anchor) }}</div></div>
                    <div class="recon-row"><div>{{ tt('Difference') }}</div><div>{{ formatSigned(st.delta) }}</div></div>
                    <p class="recon-muted mt-2">{{ tt('Check missing, duplicate, in-transit items and voucher date first; if difference comes from opening, preview replacement') }}</p>
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="compareOpen = false">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="compareOpen = false; openBaseline()">{{ tt('Checked, Preview Replace') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>

        <!-- 调整历史 -->
        <v-dialog v-model="historyOpen" max-width="460">
            <v-card>
                <v-card-title>{{ tt('Adjust History') }} · {{ account.name }}</v-card-title>
                <v-card-text>
                    <div v-if="st.history.length === 0" class="recon-muted">{{ tt('No Opening Adjustment History') }}</div>
                    <div class="recon-row" v-for="(h, i) in st.history" :key="i">
                        <div>
                            <div>{{ h.reason }}</div>
                            <div class="recon-muted">{{ formatMoney(h.old) }} → {{ formatMoney(h.value) }} · {{ startDateLabel }} {{ tt('From') }}</div>
                        </div>
                        <v-btn size="small" variant="text" :disabled="st.base === h.value" @click="restoreHistory(h.value)">{{ tt('Try Restore') }}</v-btn>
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
import {
    ACCOUNT_STATUS_COLOR,
    ACCOUNT_STATUS_TEXT_KEY,
    daysInMonth,
    formatDay,
    formatDaySlash,
    formatMoney,
    formatSigned,
    nextMonthOf,
} from '@/lib/reconciliationWorkspace.ts';
import type { WorkspaceOpeningPreview, WorkspaceRow } from '@/models/reconciliationWorkspace.ts';
import CoverageTrack from '../CoverageTrack.vue';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const view = computed(() => store.view);
const meta = computed(() => store.meta);
const st = computed(() => store.currentStatement);
const account = computed(() => store.currentAccount);

const startDateLabel = computed<string>(() => formatDaySlash(meta.value?.month || 1, 1));
const endDateLabel = computed<string>(() => formatDaySlash(meta.value?.month || 1, daysInMonth(meta.value?.year || new Date().getFullYear(), meta.value?.month || 1)));
const nextMonthDateLabel = computed<string>(() => {
    const next = nextMonthOf(meta.value?.year || new Date().getFullYear(), meta.value?.month || 1);
    return formatDaySlash(next.month, 2);
});

const openingDisplay = computed<number | null>(() => {
    if (!st.value) {
        return null;
    }
    if (st.value.base != null) {
        return st.value.base;
    }
    if (st.value.gaps.length || blocked()) {
        return null;
    }
    return st.value.calc;
});

const openingNote = computed<string>(() => {
    if (!st.value) {
        return '';
    }
    if (st.value.base != null) {
        return tt('Already Set');
    }
    if (st.value.calc != null && !st.value.gaps.length) {
        return tt('Derived Pending Confirmation');
    }
    return tt('Not Yet Determined');
});

function blocked(): boolean {
    const a = account.value;
    return !!a && a.statusKey === 'blocked';
}

function changeAmount(row: WorkspaceRow): number {
    return (store.accountIndex === 3 || store.accountIndex === 4) ? -row.amount : row.amount;
}

const actionTitle = computed<string>(() => {
    if (!st.value) {
        return '';
    }
    switch (st.value.actionKey) {
        case 'gap': return tt('Some Dates Still Uncovered');
        case 'blocked': return tt('There Are Amount Conflicts');
        case 'need-voucher': return tt('Need Closing Voucher');
        case 'suggest': return `${tt('Derived')} ${st.value.isLiability ? tt('Opening Debt') : tt('Opening Balance')} ${formatMoney(st.value.calc)}`;
        case 'delta': return `${tt('Voucher Differs From Ledger By')} ${formatSigned(st.value.delta)}`;
        default: return tt('Ledger Matches Closing Voucher');
    }
});

const actionHint = computed<string>(() => {
    if (!st.value) {
        return '';
    }
    switch (st.value.actionKey) {
        case 'gap':
            return st.value.calc != null
                ? `${tt('Can Only Derive Opening Of')} ${formatDaySlash(meta.value?.month || 1, st.value.cut)} ${tt('As')} ${formatMoney(st.value.calc)}${tt(', Cannot Cross Gap To Modify Opening')}`
                : tt('Fill statements near the end first, or save closing voucher');
        case 'blocked': return tt('Review records affecting account balance first');
        case 'need-voucher': return st.value.isLiability ? tt('Enter total debt at period end') : tt('Enter the actual balance at period end');
        case 'suggest': return tt('Suggestion only; written to account after confirmation');
        case 'delta': return tt('Keep original opening; check cutoff date, duplicates or omissions first');
        default: return tt('Difference is 0; single voucher reconciliation still needs independent evidence');
    }
});

const actionButton = computed<string>(() => {
    if (!st.value) {
        return '';
    }
    switch (st.value.actionKey) {
        case 'gap': return tt('Supplement Statements');
        case 'blocked': return tt('View Pending Review');
        case 'need-voucher': return tt('Enter Closing Voucher');
        case 'suggest': return tt('Preview Opening Adjustment');
        case 'delta': return tt('View Difference');
        default: return tt('View Current Balance');
    }
});

function handleAction(): void {
    if (!st.value) {
        return;
    }
    switch (st.value.actionKey) {
        case 'gap':
            fillMissingFiles();
            break;
        case 'blocked':
            store.reviewTab = view.value?.review.conflict.pending ? 0 : 1;
            store.go('review');
            break;
        case 'need-voucher':
            openAnchor();
            break;
        case 'suggest':
            openBaseline();
            break;
        case 'delta':
            compareOpen.value = true;
            break;
        default:
            store.go('accounts');
    }
}

function fillMissingFiles(): void {
    const account = meta.value?.accounts.find((a) => a.index === store.accountIndex);
    if (account) {
        store.importAccountIds = [account.id];
    }
    store.go('import');
}

const anchorOpen = ref<boolean>(false);
const anchorInput = ref<string>('');
const anchorError = ref<string>('');

function openAnchor(): void {
    anchorError.value = '';
    anchorInput.value = st.value?.anchor != null ? (st.value.anchor / 100).toFixed(2) : '';
    anchorOpen.value = true;
}

function saveAnchor(): void {
    const value = anchorInput.value.trim();
    store.setAnchor(store.accountIndex, value).then((result) => {
        if (!result.ok) {
            anchorError.value = result.error || '请检查金额、小数位数及欠款方向';
            return;
        }
        anchorOpen.value = false;
    });
}

const baselineOpen = ref<boolean>(false);
const baselinePreview = ref<WorkspaceOpeningPreview | null>(null);
const compareOpen = ref<boolean>(false);
const historyOpen = ref<boolean>(false);

function openBaseline(): void {
    store.previewOpening(store.accountIndex).then((result) => {
        if (!result.ok || !result.preview) {
            store.errorMessage = result.error || '无法预览期初调整';
            return;
        }
        baselinePreview.value = result.preview;
        baselineOpen.value = true;
    });
}

function confirmBaseline(): void {
    if (!st.value || !baselinePreview.value) {
        baselineOpen.value = false;
        return;
    }
    const reason = baselinePreview.value.base == null ? '期末反推' : '已核实原期初错误';
    store.confirmOpening(store.accountIndex, baselinePreview.value.previewVersion, baselinePreview.value.suggestion, reason).then((result) => {
        if (!result.ok) {
            store.errorMessage = result.error || '操作失败';
        }
        baselineOpen.value = false;
        baselinePreview.value = null;
    });
}

function restoreHistory(value: number): void {
    store.applyBase(store.accountIndex, value, '恢复旧版');
    historyOpen.value = false;
}

function viewAccountTransactions(): void {
    store.clearFilters();
    store.month = store.meta?.month || 3;
    store.filterAccount = store.accountIndex;
    store.go('transactions');
}
</script>
