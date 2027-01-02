<template>
    <f7-page @page:afterin="onPageAfterIn">
        <f7-navbar>
            <f7-nav-left back-link></f7-nav-left>
            <f7-nav-title>{{ tt('Account Statement') }}</f7-nav-title>
            <f7-nav-right>
                <f7-link icon-f7="arrow_clockwise" :aria-label="tt('Retry')" :class="{ 'disabled': store.loading }" @click="reload"></f7-link>
            </f7-nav-right>
        </f7-navbar>

        <f7-block v-if="store.loading && (!account || !st)" class="text-align-center">
            <f7-preloader />
        </f7-block>
        <f7-block strong inset class="color-red" v-if="store.errorMessage">
            <div>{{ store.errorMessage }}</div>
            <f7-button @click="reload">{{ tt('Retry') }}</f7-button>
        </f7-block>

        <template v-if="account && st && meta">
            <f7-block strong inset class="no-margin-top">
                <div class="recon-title-row">
                    <div>
                        <div class="font-weight-medium">{{ account.name }}</div>
                        <div class="recon-hint">{{ meta.period }} · {{ tt('Reconciliation Statement') }}</div>
                    </div>
                    <f7-chip :text="tt(ACCOUNT_STATUS_TEXT_KEY[account.statusKey])"></f7-chip>
                </div>
            </f7-block>

            <f7-list strong inset dividers>
                <f7-list-item :title="tt('Opening Balance')" :after="formatMoney(openingDisplay)">
                    <template #footer>{{ openingNote }}</template>
                </f7-list-item>
                <f7-list-item :title="tt('Closing Voucher')" :after="formatMoney(st.anchor)"></f7-list-item>
                <f7-list-item :title="tt('Ledger Closing')" :after="formatMoney(st.end)"></f7-list-item>
                <f7-list-item :title="tt('Current')" :after="formatMoney(st.current)"></f7-list-item>
            </f7-list>

            <f7-block strong inset class="recon-action-block" :class="actionClass">
                <div class="font-weight-medium">{{ actionTitle }}</div>
                <div class="recon-hint" v-if="actionHint">{{ actionHint }}</div>
                <div class="margin-top-half" v-if="actionKey === 'need-voucher'">
                    <f7-button fill round :class="{ 'disabled': busy }" @click="openAnchor">{{ tt('Enter Closing Voucher') }}</f7-button>
                </div>
                <div class="margin-top-half" v-else-if="actionKey === 'suggest' || actionKey === 'delta'">
                    <f7-button fill round :class="{ 'disabled': busy }" @click="openOpeningPreview">{{ tt('Preview Opening Adjustment') }}</f7-button>
                </div>
                <div class="margin-top-half" v-else-if="actionKey === 'blocked'">
                    <f7-button fill round @click="goReview">{{ tt('Open Pending Review') }}</f7-button>
                </div>
                <div class="margin-top-half" v-else-if="actionKey === 'gap'">
                    <f7-button fill round @click="showDesktopImportNote">{{ tt('Supplement Statements') }}</f7-button>
                </div>
            </f7-block>

            <f7-block strong inset v-if="st.gaps.length > 0">
                <div class="recon-hint">{{ tt('Some Dates Still Uncovered') }}</div>
                <div>{{ formatGapText(meta.month, st.gaps) }}</div>
            </f7-block>

            <f7-list strong inset dividers>
                <f7-list-item group-title>
                    {{ tt('Period Transactions') }} · {{ st.rows.length }} {{ tt('Rows') }}
                </f7-list-item>
                <f7-list-item v-for="r in st.rows" :key="r.id" :title="r.title" :subtitle="`${formatDay(r.date)} · ${r.kind}`">
                    <template #after>
                        <span :class="changeAmount(r) > 0 ? 'recon-positive' : 'recon-negative'">{{ formatSigned(changeAmount(r)) }}</span>
                    </template>
                    <template #footer>
                        {{ tt('After') }} {{ formatMoney(r.runningBalance) }}
                    </template>
                </f7-list-item>
                <f7-list-item v-if="st.rows.length === 0" :title="tt('No transaction data')"></f7-list-item>
            </f7-list>

            <f7-list strong inset dividers v-if="st.afterRows.length > 0">
                <f7-list-item group-title>{{ tt('After') }}</f7-list-item>
                <f7-list-item v-for="(r, i) in st.afterRows" :key="i" :title="r.title" :subtitle="formatDay(r.date)">
                    <template #after>{{ formatSigned(r.amount) }}</template>
                </f7-list-item>
            </f7-list>

            <f7-list strong inset dividers v-if="st.history.length > 0">
                <f7-list-item group-title>{{ tt('Adjust History') }}</f7-list-item>
                <f7-list-item v-for="(h, i) in st.history" :key="i" :title="h.reason"
                              :subtitle="`${formatMoney(h.old)} → ${formatMoney(h.value)}`"></f7-list-item>
            </f7-list>
        </template>

        <!-- 录入期末凭证 -->
        <f7-popup push swipe-to-close :opened="anchorOpen" @popup:closed="anchorOpen = false">
            <f7-page>
                <f7-navbar>
                    <div class="swipe-handler"></div>
                    <f7-nav-title>{{ tt('Enter Closing Voucher') }}</f7-nav-title>
                    <f7-nav-right>
                        <f7-link :class="{ 'disabled': busy }" @click="saveAnchor">{{ tt('Save Voucher') }}</f7-link>
                    </f7-nav-right>
                </f7-navbar>
                <f7-block strong inset v-if="account && st">
                    <div class="recon-hint">{{ account.name }} · {{ meta?.period }} · {{ endDateLabel }} {{ tt('End Of Day') }}</div>
                    <div class="recon-hint margin-top-half">
                        {{ st.isLiability ? tt('Use Total Debt, Not Available Credit') : tt('Enter the balance of the bank or wallet at that time') }}
                    </div>
                </f7-block>
                <f7-list form strong inset>
                    <f7-list-input type="number" inputmode="decimal" step="0.01"
                                  :label="tt('CNY Amount Yuan')" v-model:value="anchorInput"></f7-list-input>
                </f7-list>
                <f7-block class="color-red" v-if="anchorError">{{ anchorError }}</f7-block>
            </f7-page>
        </f7-popup>

        <!-- 预览期初调整 -->
        <f7-popup push swipe-to-close :opened="openingOpen" @popup:closed="openingOpen = false">
            <f7-page>
                <f7-navbar>
                    <div class="swipe-handler"></div>
                    <f7-nav-title>{{ tt('Preview Opening Adjustment') }}</f7-nav-title>
                </f7-navbar>
                <template v-if="openingPreview">
                    <f7-list strong inset dividers>
                        <f7-list-item :title="`${startDateLabel} ${tt('Baseline')}`"
                                      :after="`${formatMoney(openingPreview.base)} → ${formatMoney(openingPreview.suggestion)}`"></f7-list-item>
                        <f7-list-item :title="tt('Affected Rows')"
                                      :after="`${openingPreview.affectedRows} ${tt('Rows')}`"></f7-list-item>
                        <f7-list-item :title="`${endDateLabel} ${tt('Closing')}`" :after="formatMoney(openingPreview.anchor)"></f7-list-item>
                        <f7-list-item :title="`${nextMonthDateLabel} ${tt('Current Value')}`" :after="formatMoney(openingPreview.current)"></f7-list-item>
                    </f7-list>
                    <f7-block>
                        <f7-button fill round :class="{ 'disabled': busy }" @click="confirmOpening">
                            {{ openingPreview.base == null ? tt('Confirm Set Opening') : tt('Confirm Replace Opening') }}
                        </f7-button>
                    </f7-block>
                </template>
            </f7-page>
        </f7-popup>

        <!-- 期末差异 -->
        <f7-popup push swipe-to-close :opened="compareOpen" @popup:closed="compareOpen = false">
            <f7-page>
                <f7-navbar>
                    <div class="swipe-handler"></div>
                    <f7-nav-title>{{ tt('Investigate Closing Difference') }}</f7-nav-title>
                </f7-navbar>
                <f7-list strong inset dividers v-if="st">
                    <f7-list-item :title="tt('Ledger Closing')" :after="formatMoney(st.end)"></f7-list-item>
                    <f7-list-item :title="tt('Closing Voucher')" :after="formatMoney(st.anchor)"></f7-list-item>
                    <f7-list-item :title="tt('Difference')" :after="formatSigned(st.delta)"></f7-list-item>
                </f7-list>
                <f7-block>
                    <f7-button fill round @click="compareOpen = false; openOpeningPreview()">{{ tt('Checked, Preview Replace') }}</f7-button>
                </f7-block>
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
    daysInMonth,
    formatDay,
    formatDaySlash,
    formatGapText,
    formatMoney,
    formatSigned,
    nextMonthOf,
} from '@/lib/reconciliationWorkspace.ts';
import type { WorkspaceOpeningPreview, WorkspaceRow } from '@/models/reconciliationWorkspace.ts';

const props = defineProps<{
    f7route: Router.Route;
    f7router: Router.Router;
}>();

const { tt } = useI18n();
const { showToast } = useI18nUIComponents();
const store = useReconciliationWorkspaceStore();

const busy = ref<boolean>(false);
const anchorOpen = ref<boolean>(false);
const anchorInput = ref<string>('');
const anchorError = ref<string>('');
const openingOpen = ref<boolean>(false);
const openingPreview = ref<WorkspaceOpeningPreview | null>(null);
const compareOpen = ref<boolean>(false);

const meta = computed(() => store.meta);
const account = computed(() => store.currentAccount);
const st = computed(() => store.currentStatement);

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
    if (st.value.gaps.length || account.value?.statusKey === 'blocked') {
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

const actionKey = computed<string>(() => {
    if (!st.value) {
        return 'match';
    }
    if (st.value.gaps.length) {
        return 'gap';
    }
    if (account.value?.statusKey === 'blocked') {
        return 'blocked';
    }
    if (st.value.anchor == null) {
        return 'need-voucher';
    }
    if (st.value.base == null) {
        return 'suggest';
    }
    if (st.value.delta) {
        return 'delta';
    }
    return 'match';
});

const actionClass = computed<string>(() => {
    if (actionKey.value === 'match') {
        return 'recon-action-ok';
    }
    if (actionKey.value === 'blocked' || actionKey.value === 'delta') {
        return 'recon-action-error';
    }
    return 'recon-action-warn';
});

const actionTitle = computed<string>(() => {
    switch (actionKey.value) {
        case 'gap':
            return tt('Some Dates Still Uncovered');
        case 'blocked':
            return tt('There Are Amount Conflicts');
        case 'need-voucher':
            return tt('Need Voucher');
        case 'suggest':
            return tt('Opening Can Be Derived');
        case 'delta':
            return tt('Voucher Differs From Ledger');
        default:
            return tt('Ledger Matches Voucher');
    }
});

const actionHint = computed<string>(() => {
    if (!st.value) {
        return '';
    }
    switch (actionKey.value) {
        case 'gap':
            return st.value.calc != null && !st.value.gaps.length
                ? ''
                : tt('Import Files On Desktop');
        case 'blocked':
            return tt('There Are Amount Conflicts');
        case 'need-voucher':
            return st.value.isLiability
                ? tt('Enter total debt at period end')
                : tt('Enter the actual balance at period end');
        case 'suggest':
            return tt('Suggestion only; written to account after confirmation');
        case 'delta':
            return tt('Keep original opening; check cutoff date, duplicates or omissions first');
        default:
            return tt('Difference is 0; single voucher reconciliation still needs independent evidence');
    }
});

function applyAccountFromQuery(): void {
    const accountId = String(props.f7route.query?.['accountId'] || '');
    if (!accountId || !store.meta) {
        return;
    }
    const index = store.meta.accounts.findIndex((a) => a.id === accountId);
    if (index >= 0) {
        store.accountIndex = index;
    }
}

function onPageAfterIn(): void {
    applyAccountFromQuery();
    reload();
}

function reload(): void {
    store.load().then(applyAccountFromQuery);
}

function changeAmount(row: WorkspaceRow): number {
    return (store.accountIndex === 3 || store.accountIndex === 4) ? -row.amount : row.amount;
}

function showDesktopImportNote(): void {
    showToast(tt('Import Files On Desktop'), 3000);
}

function goReview(): void {
    props.f7router.navigate('/reconciliation?tab=review');
}

function openAnchor(): void {
    anchorError.value = '';
    anchorInput.value = st.value?.anchor != null ? (st.value.anchor / 100).toFixed(2) : '';
    anchorOpen.value = true;
}

function saveAnchor(): void {
    if (busy.value) {
        return;
    }
    busy.value = true;
    anchorError.value = '';
    store.setAnchor(store.accountIndex, anchorInput.value.trim()).then((result) => {
        busy.value = false;
        if (!result.ok) {
            anchorError.value = result.error || '请检查金额、小数位数及欠款方向';
            return;
        }
        anchorOpen.value = false;
    });
}

function openOpeningPreview(): void {
    if (busy.value) {
        return;
    }
    busy.value = true;
    store.previewOpening(store.accountIndex).then((result) => {
        busy.value = false;
        if (!result.ok || !result.preview) {
            showToast(result.error || '无法预览期初调整', 3000);
            return;
        }
        openingPreview.value = result.preview;
        openingOpen.value = true;
    });
}

function confirmOpening(): void {
    const preview = openingPreview.value;
    if (!preview || busy.value) {
        return;
    }
    busy.value = true;
    const reason = preview.base == null ? '期末反推' : '已核实原期初错误';
    store.confirmOpening(store.accountIndex, preview.previewVersion, preview.suggestion, reason).then((result) => {
        busy.value = false;
        if (!result.ok) {
            showToast(result.error || '操作失败', 3000);
            return;
        }
        openingOpen.value = false;
        openingPreview.value = null;
    });
}
</script>

<style scoped>
.recon-title-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
}

.recon-hint {
    font-size: 12px;
    opacity: 0.65;
}

.recon-action-block {
    border-left: 3px solid var(--f7-color-orange, #f57c00);
}

.recon-action-ok {
    border-left-color: var(--f7-color-green, #2e7d32);
}

.recon-action-warn {
    border-left-color: var(--f7-color-orange, #f57c00);
}

.recon-action-error {
    border-left-color: var(--f7-color-red, #c62828);
}

.recon-positive {
    color: var(--f7-color-green, #2e7d32);
}

.recon-negative {
    color: var(--f7-color-red, #c62828);
}
</style>
