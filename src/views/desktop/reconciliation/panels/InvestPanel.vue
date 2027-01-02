<template>
    <div v-if="view && meta">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Investment Management') }}</h1>
                <div class="recon-muted">{{ tt('By Account') }} · {{ meta.period }}</div>
            </div>
            <v-spacer />
            <v-btn variant="text" @click="openNativeAccounts">{{ tt('Open Native Accounts') }}</v-btn>
        </div>

        <v-tabs v-model="store.investTab" density="compact" class="mb-3">
            <v-tab :value="0">{{ tt('Investment Overview') }}</v-tab>
            <v-tab :value="1">{{ tt('Asset Valuation') }}</v-tab>
            <v-tab :value="2">{{ tt('Plans') }}</v-tab>
            <v-tab :value="3">{{ tt('Execution Records') }}</v-tab>
        </v-tabs>

        <!-- 投资概览 -->
        <template v-if="store.investTab === 0">
            <div class="recon-metrics">
                <div class="recon-metric">
                    <div class="recon-muted">{{ tt('TianTian Fund Principal') }}</div>
                    <div class="num">{{ formatMoney(fundAccount?.end) }}</div>
                    <div class="recon-muted">{{ tt('Excludes Market Value Change') }}</div>
                </div>
                <div class="recon-metric">
                    <div class="recon-muted">{{ endDateLabel }} {{ tt('Market Value') }}</div>
                    <div class="num">{{ formatMoney(invest.values[0]) }}</div>
                    <div class="recon-muted">{{ tt('Latest Snapshot') }}</div>
                </div>
                <div class="recon-metric">
                    <div class="recon-muted">{{ tt('Period Gain Loss') }}</div>
                    <div class="num">{{ formatMoney(invest.gain) }}</div>
                    <div class="recon-muted">{{ tt('Same Basis Sample') }}</div>
                </div>
            </div>

            <v-card variant="outlined" class="mb-3">
                <v-card-title>{{ tt('Account Market Value') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row cursor-pointer" :key="p" v-for="(p, i) in invest.products" @click="store.investTab = 1">
                        <div>
                            <div class="font-weight-medium">{{ p }}</div>
                            <div class="recon-muted">{{ invest.values[i] == null ? tt('Valuation Pending') : `${endDateLabel} · ${tt('Manual Snapshot')}` }}</div>
                        </div>
                        <v-btn variant="text">{{ formatMoney(invest.values[i]) }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>

            <v-alert type="info" variant="tonal">
                <div class="font-weight-medium mb-1">{{ tt('TianTian Fund Gain Calculation') }}</div>
                <div class="recon-muted mb-2">{{ gainExplanation }}</div>
                <v-btn size="small" color="primary" variant="tonal" @click="store.investTab = 1">{{ tt('Batch Valuation') }}</v-btn>
            </v-alert>
        </template>

        <!-- 资产估值 -->
        <template v-if="store.investTab === 1">
            <v-card variant="outlined" class="mb-3">
                <v-card-title>{{ tt('Batch Valuation') }} · {{ endDateLabel }}</v-card-title>
                <v-card-text>
                    <p class="recon-muted mb-2">{{ tt('Unit yuan; blank keeps existing record; securities value includes cash') }}</p>
                    <div class="recon-row" v-for="(p, i) in invest.products" :key="p">
                        <div>{{ p }}</div>
                        <v-text-field density="compact" hide-details variant="outlined" style="max-width: 160px;"
                                      type="number" min="0" step=".01" :label="tt('Amount')"
                                      v-model="valInputs[i]" />
                    </div>
                    <div class="recon-red mt-2" v-if="valError">{{ valError }}</div>
                    <div class="recon-tools">
                        <v-btn size="small" color="primary" variant="flat" @click="saveValues">{{ tt('Save Valuation') }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>

            <v-card variant="outlined">
                <v-card-title>{{ tt('Valuation Versions') }}</v-card-title>
                <v-card-text>
                    <div v-if="invest.versions.length === 0" class="recon-muted">{{ tt('No Historical Versions') }}</div>
                    <div class="recon-row" v-for="(_, i) in invest.versions" :key="i">
                        <div>{{ tt('Version') }} {{ i + 1 }} · {{ endDateLabel }}</div>
                        <v-btn size="small" variant="text" @click="openVersion(i)">{{ tt('View Details') }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>

            <v-dialog v-model="versionOpen" max-width="380">
                <v-card>
                    <v-card-title>{{ tt('Valuation Version') }} {{ versionIndex + 1 }}</v-card-title>
                    <v-card-text>
                        <div class="recon-row" v-for="(p, i) in invest.products" :key="p">
                            <div>{{ p }}</div>
                            <div>{{ formatMoney(invest.versions[versionIndex]?.[i]) }}</div>
                        </div>
                    </v-card-text>
                </v-card>
            </v-dialog>
        </template>

        <!-- 定投计划 -->
        <template v-if="store.investTab === 2">
            <v-card variant="outlined" class="mb-3">
                <v-card-title>{{ tt('Independent Plans') }} · 04/01 {{ tt('From') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row" v-for="(o, i) in invest.others" :key="i">
                        <div>{{ o.product }}</div>
                        <div>{{ o.frequency }} {{ formatMoney(o.amount) }}</div>
                    </div>
                    <v-btn size="small" variant="outlined" @click="openAddPlan">{{ tt('Add Plan') }}</v-btn>
                </v-card-text>
            </v-card>

            <v-card variant="outlined" class="mb-3">
                <v-card-title>{{ tt('TianTian Fund · CMB Deduction') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row" v-for="(p, i) in invest.plans" :key="i">
                        <div>{{ tt('Version') }} {{ i + 1 }} · {{ p.effectiveDate }} {{ tt('From') }}</div>
                        <div>{{ p.frequency }} {{ formatMoney(p.amount) }}</div>
                    </div>
                    <p class="recon-muted my-2">{{ tt('Plan only creates expectation; actual deduction posts; changes take effect next month') }}</p>
                    <v-btn size="small" color="primary" variant="flat" @click="openChangePlan">{{ tt('Change Next Month Plan') }}</v-btn>
                </v-card-text>
            </v-card>

            <v-card variant="outlined">
                <v-card-title>{{ tt('0324 Actual Deduction') }}</v-card-title>
                <v-card-text>
                    <div v-if="hasFundTransfer" class="recon-row">
                        <div>{{ tt('Transfer') }} {{ formatMoney(8000) }}</div>
                        <div>{{ invest.planNote || tt('Pending Label') }}</div>
                    </div>
                    <div v-else class="recon-muted">{{ tt('Visible After Importing Savings Late-Month Statement') }}</div>
                    <div class="recon-tools" v-if="hasFundTransfer">
                        <v-btn size="small" variant="outlined" @click="setNote('手动追加')">{{ tt('Mark As Additional') }}</v-btn>
                        <v-btn size="small" variant="text" @click="setNote('')">{{ tt('Remove Label') }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>
        </template>

        <!-- 执行记录 -->
        <template v-if="store.investTab === 3">
            <v-alert type="info" variant="tonal" class="mb-3">
                <div class="font-weight-medium mb-1">{{ tt('Independent Drill Not Included In Period Ledger') }}</div>
                <div class="recon-muted">{{ tt('Two failures 36 yuan each; May 2 additional 84 does not offset plan; June 4 six 12-yuan entries can be reallocated') }}</div>
            </v-alert>

            <div class="recon-metrics">
                <div class="recon-metric">
                    <div class="recon-muted">{{ tt('Actual Investment') }}</div>
                    <div class="num">{{ formatMoney(invest.execution.actual) }}</div>
                    <div class="recon-muted">{{ tt('Includes Manual Addition') }}</div>
                </div>
                <div class="recon-metric">
                    <div class="recon-muted">{{ tt('Paid Amount') }}</div>
                    <div class="num">{{ formatMoney(invest.execution.paid) }}</div>
                    <div class="recon-muted">{{ tt('Unallocated') }} {{ formatMoney(invest.execution.assigned0) }}</div>
                </div>
                <div class="recon-metric">
                    <div class="recon-muted">{{ tt('Completed Items') }}</div>
                    <div class="num">{{ invest.execution.doneCount }} / 2</div>
                    <div class="recon-muted">{{ tt('Original Failures Retained') }}</div>
                </div>
            </div>

            <v-card variant="outlined" class="mb-3">
                <v-card-title>{{ tt('Execution Statistics') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row"><div>{{ tt('Auto Success Rate') }}</div><div>{{ invest.execution.autoSuccessRate }}% · {{ tt('Both Failed') }}</div></div>
                    <div class="recon-row"><div>{{ tt('Completion Rate After Allocation') }}</div><div>{{ invest.execution.completionRate }}%</div></div>
                </v-card-text>
            </v-card>

            <v-card variant="outlined" class="mb-3">
                <v-card-title>{{ tt('Failed Plans') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row"><div>{{ tt('Failure Item') }} 1</div><div>{{ tt('Remaining') }} {{ formatMoney(invest.execution.failure1) }}</div></div>
                    <div class="recon-row"><div>{{ tt('Failure Item') }} 2</div><div>{{ tt('Remaining') }} {{ formatMoney(invest.execution.failure2) }}</div></div>
                </v-card-text>
            </v-card>

            <v-card variant="outlined">
                <v-card-title>{{ tt('Allocation Per Entry · Only Changes Association') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row"><div>05/02 · {{ tt('Manual Addition') }}</div><div class="recon-amount">{{ formatMoney(8400) }}</div></div>
                    <div class="recon-row" v-for="(a, i) in invest.execution.alloc" :key="i">
                        <div>06/04 #{{ i + 1 }} · {{ formatMoney(1200) }}</div>
                        <v-select density="compact" hide-details variant="outlined" style="max-width: 150px;"
                                  :items="allocOptions" item-title="title" item-value="value"
                                  :model-value="a" @update:model-value="(v) => doAssign(i, v)" />
                    </div>
                    <div class="recon-tools">
                        <v-btn size="small" variant="outlined" @click="setAllocThree">{{ tt('Assign Three Each') }}</v-btn>
                        <v-btn size="small" variant="outlined" @click="store.setAlloc([0, 0, 0, 0, 0, 0])">{{ tt('Remove Allocation') }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>
        </template>

        <!-- 变更计划 -->
        <v-dialog v-model="planOpen" max-width="420">
            <v-card>
                <v-card-title>{{ planAddMode ? tt('Add Independent Plan') : tt('Change Plan') }}</v-card-title>
                <v-card-text>
                    <v-select density="compact" variant="outlined" :label="tt('Product')" :items="invest.products.slice(1)" v-model="planProduct" v-if="planAddMode" />
                    <p class="recon-muted mb-2">04/01 {{ tt('Effective; original plan and history retained') }}</p>
                    <v-select density="compact" variant="outlined" :label="tt('Frequency')" :items="FREQS" v-model="planFrequency" />
                    <v-text-field density="compact" variant="outlined" type="number" :label="tt('Plan Amount')" v-model="planAmount" />
                    <div class="recon-red" v-if="planError">{{ planError }}</div>
                </v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="planOpen = false">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="savePlan">{{ tt('Save Version') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import { daysInMonth, formatDaySlash, formatMoney } from '@/lib/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();
const router = useRouter();

function openNativeAccounts(): void {
    void router.push('/account/list');
}

const FREQS = ['每日', '每周', '每月', '交易日'];
const allocOptions = [
    { value: 0, title: '未分配' },
    { value: 1, title: '失败项 1' },
    { value: 2, title: '失败项 2' },
];

const view = computed(() => store.view);
const meta = computed(() => store.meta);
const invest = computed(() => view.value?.invest ?? {
    products: [], values: [], versions: [], gainAvailable: false, gain: null, plans: [], others: [], planNote: '',
    execution: { actual: 0, assigned0: 0, paid: 0, failure1: 0, failure2: 0, doneCount: 0, autoSuccessRate: 0, completionRate: 0, alloc: [0, 0, 0, 0, 0, 0] },
});
const endDateLabel = computed<string>(() => formatDaySlash(meta.value?.month || 1, daysInMonth(meta.value?.year || new Date().getFullYear(), meta.value?.month || 1)));
const fundAccount = computed(() => view.value?.accounts.find((a) => a.index === 3) ?? null);
const hasFundTransfer = computed<boolean>(() => view.value?.rows.some((r) => r.id === 'f') ?? false);

const gainExplanation = computed<string>(() => {
    if (!invest.value.gainAvailable) {
        return tt('Wait for late-period investment transfer and period-end valuation');
    }
    const n = view.value?.accounts.find((a) => a.index === 3)?.net ?? 0;
    return `${formatMoney(invest.value.values[0])} − ${tt('Opening Market Value')} ¥40.00 − ${tt('Invested')} ${formatMoney(n)} = ${formatMoney(invest.value.gain)}。${tt('This example has an independent opening snapshot and complete fund scope')}`;
});

// 资产估值输入
const valInputs = ref<string[]>(invest.value.products.map((_, i) => invest.value.values[i] != null ? (invest.value.values[i]! / 100).toFixed(2) : ''));
const valError = ref<string>('');

const versionOpen = ref<boolean>(false);
const versionIndex = ref<number>(0);

function openVersion(index: number): void {
    versionIndex.value = index;
    versionOpen.value = true;
}

function saveValues(): void {
    valError.value = '';
    store.storeValues(valInputs.value.map((x) => (x.trim() ? x.trim() : null))).then((result) => {
        if (!result.ok) {
            valError.value = result.error || '请填写非负金额，最多两位小数';
            return;
        }
        store.investTab = 0;
    });
}

// 计划
const planOpen = ref<boolean>(false);
const planAddMode = ref<boolean>(false);
const planProduct = ref<string>(invest.value.products[1] ?? '');
const planFrequency = ref<string>('每日');
const planAmount = ref<string>('30');
const planError = ref<string>('');

function openAddPlan(): void {
    planAddMode.value = true;
    planProduct.value = invest.value.products[1] ?? '';
    planFrequency.value = '每日';
    planAmount.value = '30';
    planError.value = '';
    planOpen.value = true;
}

function openChangePlan(): void {
    planAddMode.value = false;
    planFrequency.value = '每日';
    planAmount.value = '30';
    planError.value = '';
    planOpen.value = true;
}

function savePlan(): void {
    planError.value = '';
    const promise = planAddMode.value
        ? store.addPlan({ product: planProduct.value, amount: planAmount.value, frequency: planFrequency.value })
        : store.changePlan({ amount: planAmount.value, frequency: planFrequency.value });
    promise.then((result) => {
        if (!result.ok) {
            planError.value = result.error || '请填写有效正金额';
            return;
        }
        planOpen.value = false;
    });
}

function setNote(note: string): void {
    store.setPlanNote(note);
}

function doAssign(index: number, target: number): void {
    store.assign(index, target).then((result) => {
        if (!result.ok) {
            store.errorMessage = result.error || '操作失败';
        }
    });
}

function setAllocThree(): void {
    store.setAlloc([1, 1, 1, 2, 2, 2]);
}
</script>
