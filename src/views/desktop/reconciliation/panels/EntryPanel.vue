<template>
    <div>
        <div class="recon-title">
            <div>
                <h1>{{ tt('Confirm Entry') }}</h1>
                <div class="recon-muted">{{ preview ? preview.batchId : '' }}</div>
            </div>
            <v-spacer />
            <v-btn variant="text" :disabled="store.importLoading" @click="store.go('preview')">{{ tt('Back To Analysis') }}</v-btn>
        </div>

        <v-alert v-if="store.importError" type="error" variant="tonal" density="compact" class="mb-3">
            {{ store.importError }}
        </v-alert>
        <v-progress-linear v-if="store.importLoading" indeterminate class="mb-3" />

        <template v-if="preview">
            <v-card variant="tonal" color="success" class="mb-3">
                <v-card-text class="d-flex flex-wrap align-center ga-3">
                    <v-icon :icon="mdiCheckCircleOutline" size="24" />
                    <div>
                        <div class="font-weight-medium">{{ tt('Account Ownership Confirmed') }}</div>
                        <div class="recon-muted">{{ tt('Source Accounts') }}</div>
                    </div>
                    <v-spacer />
                    <div class="d-flex flex-wrap ga-2">
                        <v-chip v-for="account in confirmedAccounts" :key="account.accountId"
                                size="small" variant="flat" color="success">
                            {{ account.name }}
                        </v-chip>
                    </div>
                </v-card-text>
            </v-card>

            <v-card variant="outlined" class="mb-3">
                <v-card-title>{{ tt('Entry Rules') }}</v-card-title>
                <v-card-text class="recon-muted text-body-2">
                    <div>• {{ tt('Entry Rule Unique Match') }}</div>
                    <div>• {{ tt('Entry Rule Missing Funding') }}</div>
                    <div>• {{ tt('Entry Rule Split Funding') }}</div>
                </v-card-text>
            </v-card>

            <v-tabs v-model="tab" density="compact" class="mb-2">
                <v-tab :key="g.key" :value="g.key" v-for="g in groupTabs">
                    {{ tt(g.label) }} {{ preview.counts[g.key] }}
                </v-tab>
            </v-tabs>

            <div class="recon-tools">
                <v-btn size="small" variant="outlined" @click="store.selectAllImportEvents()">{{ tt('Select All Across Pages') }}</v-btn>
                <v-btn size="small" variant="outlined" @click="store.clearImportSelection()">{{ tt('Select None') }}</v-btn>
                <v-select density="compact" hide-details variant="outlined" style="max-width: 140px;"
                          :label="tt('Rows Per Page')" :items="[50, 10]" v-model="store.pageSize" />
            </div>

            <v-card variant="outlined" class="mb-3">
                <v-card-text>
                    <div v-if="visibleEvents.length === 0" class="recon-muted">{{ tt('No Records In This Group') }}</div>
                    <div v-else style="overflow-x: auto;">
                        <v-table density="compact">
                            <thead>
                                <tr>
                                    <th style="width: 42px;"></th>
                                    <th>{{ tt('Date') }}</th>
                                    <th>{{ tt('Summary') }}</th>
                                    <th>{{ tt('Account') }}</th>
                                    <th style="text-align: right;">{{ tt('Amount') }}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="e in visibleEvents" :key="e.eventId">
                                    <td>
                                        <v-checkbox-btn v-if="e.selectable"
                                                        :model-value="store.importSelectedEventIds.includes(e.eventId)"
                                                        @update:model-value="store.toggleImportEvent(e.eventId)" />
                                        <v-icon v-else :icon="mdiMinusCircleOutline" size="18" class="text-medium-emphasis" />
                                    </td>
                                    <td class="text-no-wrap">{{ formatEventDate(e.time) }}</td>
                                    <td>
                                        <div class="font-weight-medium">{{ eventDisplayName(e) }}</div>
                                        <div v-if="showEventDescription(e)" class="recon-muted">{{ e.description }}</div>
                                        <div v-if="e.note" class="recon-muted">{{ e.note }}</div>
                                        <div v-if="e.reason && e.reason !== e.description && e.reason !== e.name" class="recon-muted">{{ e.reason }}</div>
                                        <div v-if="e.category" class="recon-muted">{{ e.category }}</div>
                                    </td>
                                    <td>{{ eventAccountNames(e) }}</td>
                                    <td class="text-right">
                                        <div class="recon-amount" :class="e.amount > 0 ? 'recon-green' : 'recon-red'">
                                            {{ formatAmount(e.amount) }}
                                        </div>
                                    </td>
                                </tr>
                            </tbody>
                        </v-table>
                    </div>
                </v-card-text>
            </v-card>

            <div class="recon-tools" v-if="groupEvents.length > store.pageSize">
                <v-btn size="small" variant="outlined" :disabled="store.page === 0" @click="store.page--">{{ tt('Previous Page') }}</v-btn>
                <span class="recon-muted">{{ store.page + 1 }} / {{ totalPages }}</span>
                <v-btn size="small" variant="outlined" :disabled="store.page + 1 >= totalPages" @click="store.page++">{{ tt('Next Page') }}</v-btn>
            </div>

            <v-card variant="outlined" class="mb-3" v-if="impactRows.length > 0">
                <v-card-title>{{ tt('Account Changes Of Selected Transactions') }}</v-card-title>
                <v-card-text>
                    <div class="recon-row" v-for="ic in impactRows" :key="ic.accountId">
                        <div>{{ ic.accountName }}</div>
                        <div class="recon-amount" :class="ic.net > 0 ? 'recon-green' : 'recon-red'">{{ formatAmount(ic.net) }}</div>
                    </div>
                </v-card-text>
            </v-card>

            <v-alert v-if="badDependency" type="error" variant="tonal" class="mb-3">
                <div class="font-weight-medium mb-1">{{ tt('Refund Missing Original Entry') }}</div>
                <div class="recon-muted">{{ tt('Select the original expense first or deselect this refund') }}</div>
            </v-alert>
            <v-alert v-else-if="selectedEvents.length === 0" type="info" variant="tonal" class="mb-3">
                <div class="font-weight-medium mb-1">{{ tt('No Events Selected') }}</div>
                <div class="recon-muted">{{ tt('Unselected events stay in pending review') }}</div>
            </v-alert>

            <v-card v-if="selectedEvents.length > 0 && !badDependency" variant="outlined" class="pa-4 d-flex flex-wrap align-center ga-3">
                <div class="flex-grow-1">
                    <div class="font-weight-medium">
                        {{ tt('New') }} {{ selectedNewRows }} {{ tt('Rows') }} ·
                        {{ tt('Merge') }} {{ selectedMergeCount }} {{ tt('Rows') }} ·
                        {{ tt('Question') }} {{ preview.counts.question }} {{ tt('Rows') }}
                    </div>
                    <div class="recon-muted">{{ tt('Merge only adds evidence; questions stay pending') }}</div>
                </div>
                <v-btn variant="outlined" :disabled="store.importLoading" @click="store.go('preview')">{{ tt('Back To Analysis') }}</v-btn>
                <v-btn color="primary" variant="flat" :disabled="store.importLoading" @click="commit">
                    {{ selectedNewRows > 0 ? `${tt('Confirm Import')} (${selectedNewRows})` : `${tt('Confirm Merge')} (${selectedMergeCount})` }}
                </v-btn>
            </v-card>
        </template>

        <v-card v-else-if="!store.importLoading" variant="outlined">
            <v-card-text>
                <div class="recon-muted mb-3">{{ tt('No Files Selected') }}</div>
                <v-btn color="primary" variant="flat" @click="store.go('import')">{{ tt('Select Files') }}</v-btn>
            </v-card-text>
        </v-card>
    </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { mdiCheckCircleOutline, mdiMinusCircleOutline } from '@mdi/js';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import { getLocalDatetimeFromUnixTime } from '@/lib/datetime.ts';
import type { ReconciliationPreviewEvent } from '@/models/reconciliation.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const tab = ref<'new' | 'merge' | 'question' | 'ignore'>('new');

const groupTabs: { key: 'new' | 'merge' | 'question' | 'ignore'; label: string }[] = [
    { key: 'new', label: 'New' },
    { key: 'merge', label: 'Merge' },
    { key: 'question', label: 'Question' },
    { key: 'ignore', label: 'Ignore' },
];

const preview = computed(() => store.importPreview);
const events = computed<ReconciliationPreviewEvent[]>(() => preview.value?.events ?? []);
const selectedEvents = computed(() => events.value.filter((e) => store.importSelectedEventIds.includes(e.eventId)));
const selectedNewRows = computed(() => selectedEvents.value
    .filter((e) => e.group === 'new')
    .reduce((total, e) => total + (e.newRowCount ?? 1), 0));
const selectedMergeCount = computed(() => selectedEvents.value.filter((e) => e.group === 'merge').length);

function isEmptyDisplayValue(value: string | undefined): boolean {
    const trimmed = (value ?? '').trim();
    return trimmed === '' || /^[/／\-—–\s]+$/.test(trimmed);
}

function eventDisplayName(event: ReconciliationPreviewEvent): string {
    if (!isEmptyDisplayValue(event.name)) {
        return (event.name ?? '').trim();
    }
    if (!isEmptyDisplayValue(event.description)) {
        return (event.description ?? '').trim();
    }
    switch (event.source) {
        case 'wechat':
            return tt('WeChat Pay');
        case 'alipay':
            return tt('Alipay');
        case 'savings':
            return tt('Savings Account');
        case 'card':
            return tt('Credit Card');
        default:
            return tt('Transaction');
    }
}

function showEventDescription(event: ReconciliationPreviewEvent): boolean {
    if (isEmptyDisplayValue(event.description)) {
        return false;
    }
    const description = (event.description ?? '').trim();
    return description !== (event.name ?? '').trim();
}

const badDependency = computed(() => selectedEvents.value.some((e) => {
    if (!e.dependsOn || e.dependencyReady) {
        return false;
    }
    return !store.importSelectedEventIds.includes(e.dependsOn);
}));

const groupEvents = computed(() => events.value.filter((e) => e.group === tab.value));
const visibleEvents = computed(() => {
    const from = store.page * store.pageSize;
    return groupEvents.value.slice(from, from + store.pageSize);
});
const totalPages = computed(() => Math.max(1, Math.ceil(groupEvents.value.length / store.pageSize)));

const impactRows = computed(() => preview.value?.summary?.accountImpacts ?? []);

const accountNames = computed<Record<string, string>>(() => {
    const names: Record<string, string> = {};
    for (const account of store.meta?.accounts ?? []) {
        names[account.id] = account.name;
    }
    for (const impact of impactRows.value) {
        names[impact.accountId] = impact.accountName;
    }
    for (const file of preview.value?.files ?? []) {
        for (const candidate of file.accountCandidates ?? []) {
            if (candidate.name) {
                names[candidate.accountId] = candidate.name;
            }
        }
    }
    return names;
});

const confirmedAccounts = computed(() => {
    const accounts = new Map<string, { accountId: string, name: string }>();
    for (const file of preview.value?.files ?? []) {
        if (file.status !== 'ok' || !file.accountId) {
            continue;
        }
        if (!accounts.has(file.accountId)) {
            accounts.set(file.accountId, {
                accountId: file.accountId,
                name: accountNames.value[file.accountId] || file.accountId,
            });
        }
    }
    return Array.from(accounts.values());
});

watch(tab, () => {
    store.page = 0;
});

function formatEventDate(unixTime: number): string {
    const date = getLocalDatetimeFromUnixTime(unixTime);
    return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`;
}

function formatAmount(amount: number): string {
    return (amount < 0 ? '-' : '+') + (Math.abs(amount) / 100).toFixed(2);
}

function eventAccountNames(event: ReconciliationPreviewEvent): string {
    const ids = event.components && event.components.length > 0
        ? event.components.map((component) => component.accountId)
        : [event.accountId];
    const names = ids.map((id) => accountNames.value[id] || id).filter((name) => !!name);
    return Array.from(new Set(names)).join(' / ');
}

function commit(): void {
    store.commitImport().then((result) => {
        if (!result.ok && result.error) {
            store.importError = result.error;
        }
    });
}
</script>
