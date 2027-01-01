<template>
    <div v-if="preview">
        <div class="d-flex align-start ga-4 mb-4">
            <div class="flex-grow-1">
                <h1 class="text-h5 font-weight-medium">{{ tt('Analyze And Confirm Accounts') }}</h1>
                <div class="recon-muted mt-1">{{ tt('Confirm Flow Range And Account Before Entry') }}</div>
            </div>
            <v-btn variant="text" :disabled="store.importLoading" @click="store.go('import')">{{ tt('Change Files') }}</v-btn>
        </div>

        <v-alert v-if="store.importError" type="error" variant="tonal" class="mb-3">
            {{ store.importError }}
        </v-alert>

        <v-card variant="outlined">
            <v-card-title class="d-flex align-center ga-2">
                <span>{{ tt('Files') }} · {{ preview.files.length }}</span>
            </v-card-title>
            <v-card-text>
                <div class="recon-muted mb-2">{{ tt('Flow Range And Account Can Be Adjusted Before Entry') }}</div>
                <div style="overflow-x: auto;">
                    <v-table density="compact">
                        <thead>
                            <tr>
                                <th>{{ tt('File') }}</th>
                                <th>{{ tt('Source') }}</th>
                                <th>{{ tt('Flow Range') }}</th>
                                <th>{{ tt('Bill Account') }}</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="f in preview.files" :key="f.fileId">
                                <td style="min-width: 220px;">
                                    <div class="font-weight-medium">{{ f.name || f.fileId }}</div>
                                    <div v-if="f.status !== 'ok'" class="text-caption text-error mt-1">{{ f.error || f.status }}</div>
                                    <div v-if="f.status !== 'ok'" class="mt-1">
                                        <v-btn size="x-small" variant="outlined" color="primary" :disabled="store.importLoading"
                                               @click="requestReupload(f.fileId)">
                                            {{ tt('Re-upload') }}
                                        </v-btn>
                                    </div>
                                </td>
                                <td>{{ kindLabel(f.kind) }}</td>
                                <td>
                                    <div class="flow-range" v-if="f.status === 'ok'">
                                        <input class="flow-range-input"
                                               :class="{ 'flow-range-invalid': isRangeInvalid(f.fileId) }"
                                               type="text" maxlength="10" placeholder="YYYY-MM-DD"
                                               :aria-label="`${tt('Start Date')} ${f.name || f.fileId}`"
                                               :value="store.getImportFileRange(f.fileId).start"
                                               :disabled="store.importLoading"
                                               @input="setFlowRange(f.fileId, 'start', $event)" />
                                        <span class="flow-range-separator">{{ tt('To') }}</span>
                                        <input class="flow-range-input"
                                               :class="{ 'flow-range-invalid': isRangeInvalid(f.fileId) }"
                                               type="text" maxlength="10" placeholder="YYYY-MM-DD"
                                               :aria-label="`${tt('End Date')} ${f.name || f.fileId}`"
                                               :value="store.getImportFileRange(f.fileId).end"
                                               :disabled="store.importLoading"
                                               @input="setFlowRange(f.fileId, 'end', $event)" />
                                    </div>
                                    <span v-else class="recon-muted">—</span>
                                </td>
                                <td style="min-width: 260px;">
                                    <div v-if="f.status === 'ok'" class="account-field"
                                         :ref="(el) => setAccountFieldRef(f.fileId, el)">
                                        <v-combobox
                                            :model-value="accountTexts[f.fileId] || ''"
                                            :items="accountOptionsFor(f)"
                                            item-title="title"
                                            item-value="name"
                                            density="compact"
                                            variant="outlined"
                                            hide-details
                                            :placeholder="tt('Select Or Type An Account')"
                                            :prepend-inner-icon="mdiMagnify"
                                            :disabled="store.importLoading"
                                            @update:model-value="(value) => onAccountValueChange(f, value)"
                                            @blur="onAccountBlur(f)"
                                        />
                                    </div>
                                    <span v-else class="recon-muted">—</span>
                                </td>
                            </tr>
                        </tbody>
                    </v-table>
                </div>
                <div class="recon-muted mt-3">{{ tt('Type A New Account Name And Create It In Place') }}</div>
            </v-card-text>
        </v-card>

        <div class="d-flex justify-end ga-3 mt-4">
            <v-btn variant="outlined" :disabled="store.importLoading" @click="store.go('import')">{{ tt('Change Files') }}</v-btn>
            <v-btn color="primary" variant="flat" :disabled="!canConfirm || store.importLoading"
                   :loading="store.importLoading" @click="confirmAccounts">
                {{ tt('Confirm Accounts And Continue') }}
            </v-btn>
        </div>

        <input ref="fileInput" type="file" class="d-none" @change="onReuploadChange" />

        <v-menu v-model="createAccountOpen"
                :activator="createAccountActivator"
                :open-on-click="false"
                :open-on-focus="false"
                :close-on-content-click="false"
                location="bottom start"
                :offset="[0, 6]">
            <v-card class="account-create-card" width="420">
                <v-card-text>
                    <div class="text-subtitle-1 font-weight-medium mb-3">{{ tt('Create Account') }}</div>
                    <v-select v-model="createForm.type"
                              :items="createTypeOptions"
                              item-title="displayName"
                              item-value="type"
                              density="compact"
                              variant="outlined"
                              hide-details
                              :label="tt('Account Type')" />
                    <v-select v-model="createForm.category"
                              :items="createCategoryOptions"
                              item-title="displayName"
                              item-value="type"
                              density="compact"
                              variant="outlined"
                              hide-details
                              class="mt-3"
                              :label="tt('Account Category')" />
                    <v-text-field v-model="createForm.name"
                                  density="compact"
                                  variant="outlined"
                                  hide-details
                                  class="mt-3"
                                  :label="tt('Account Name')" />
                    <v-select v-model="createForm.currency"
                              :items="createCurrencyOptions"
                              item-title="displayName"
                              item-value="currencyCode"
                              density="compact"
                              variant="outlined"
                              hide-details
                              class="mt-3"
                              :label="tt('Default Currency')" />
                    <div v-if="createError" class="text-caption text-error mt-2">{{ createError }}</div>
                    <div class="d-flex justify-end ga-2 mt-4">
                        <v-btn variant="text" :disabled="creatingSubmitting" @click="closeCreateAccount">{{ tt('Cancel') }}</v-btn>
                        <v-btn color="primary" variant="flat" :loading="creatingSubmitting" @click="createAccount">{{ tt('Create Account') }}</v-btn>
                    </div>
                </v-card-text>
            </v-card>
        </v-menu>
    </div>

    <v-card v-else-if="!store.importLoading" variant="outlined">
        <v-card-text>
            <div class="recon-muted mb-3">{{ tt('No Files Selected') }}</div>
            <v-btn color="primary" variant="flat" @click="store.go('import')">{{ tt('Select Files') }}</v-btn>
        </v-card-text>
    </v-card>
</template>

<script setup lang="ts">
import { computed, reactive, ref, shallowRef, useTemplateRef, watch } from 'vue';
import { mdiMagnify } from '@mdi/js';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import { useSettingsStore } from '@/stores/setting.ts';
import { useUserStore } from '@/stores/user.ts';
import { AccountCategory, AccountType } from '@/core/account.ts';
import { Account } from '@/models/account.ts';
import { isValidFlowRange } from '@/lib/reconciliation.ts';
import { getCurrentUnixTime } from '@/lib/datetime.ts';
import { generateRandomUUID } from '@/lib/misc.ts';
import services from '@/lib/services.ts';
import type {
    ReconciliationAccountCandidate,
    ReconciliationPreviewFile,
    ReconciliationSourceKind,
} from '@/models/reconciliation.ts';

const { tt, getAllAccountCategories, getAllAccountTypes, getAllCurrencies } = useI18n();
const store = useReconciliationWorkspaceStore();
const settingsStore = useSettingsStore();
const userStore = useUserStore();
const fileInput = useTemplateRef<HTMLInputElement>('fileInput');

const preview = computed(() => store.importPreview);
const replacingFileId = ref<string | null>(null);
const accountTexts = reactive<Record<string, string>>({});
const extraAccounts = ref<Record<string, ReconciliationAccountCandidate[]>>({});
const accountFieldEls = new Map<string, HTMLElement>();

const createAccountOpen = ref(false);
const createAccountActivator = shallowRef<HTMLElement | undefined>(undefined);
const creatingFileId = ref('');
const creatingSubmitting = ref(false);
const createError = ref('');
const createForm = reactive({
    type: AccountType.SingleAccount.type,
    category: AccountCategory.CheckingAccount.type,
    name: '',
    currency: userStore.currentUserDefaultCurrency || 'CNY',
});

const kindLabels: Record<ReconciliationSourceKind, string> = {
    savings: 'Savings Account',
    card: 'Credit Card',
    wechat: 'WeChat Pay',
    alipay: 'Alipay',
};

const allAccountCategories = computed(() => getAllAccountCategories(settingsStore.appSettings.accountCategoryOrders));
const createTypeOptions = computed(() => getAllAccountTypes());
const createCurrencyOptions = computed(() => getAllCurrencies());
const creatingFile = computed(() => preview.value?.files.find((file) => file.fileId === creatingFileId.value));
const createCategoryOptions = computed(() => {
    const kind = creatingFile.value?.kind;
    const allowed = compatibleCategoryTypes(kind);
    return allAccountCategories.value.filter((category) => allowed.includes(category.type));
});
const canConfirm = computed(() => {
    const files = preview.value?.files ?? [];
    const parsedFiles = files.filter((file) => file.status === 'ok');
    if (parsedFiles.length === 0) {
        return false;
    }
    return parsedFiles.every((file) => {
        const accountId = store.importFileAccounts[file.fileId];
        return !!accountId && isValidFlowRange(store.getImportFileRange(file.fileId));
    });
});

function compatibleCategoryTypes(kind: ReconciliationSourceKind | undefined): number[] {
    switch (kind) {
        case 'savings':
            return [
                AccountCategory.CheckingAccount.type,
                AccountCategory.SavingsAccount.type,
                AccountCategory.CertificateOfDeposit.type,
            ];
        case 'card':
            return [AccountCategory.CreditCard.type];
        case 'wechat':
        case 'alipay':
            return [AccountCategory.VirtualAccount.type];
        default:
            return [];
    }
}

function defaultCategoryType(kind: ReconciliationSourceKind | undefined): number {
    return compatibleCategoryTypes(kind)[0] ?? AccountCategory.CheckingAccount.type;
}

function kindLabel(kind: ReconciliationSourceKind): string {
    const label = kindLabels[kind];
    return label ? tt(label) : kind;
}

type AccountOption = ReconciliationAccountCandidate & { name: string, title: string };

function normalizeCandidate(candidate: ReconciliationAccountCandidate): AccountOption {
    const name = candidate.name || candidate.accountId;
    return { ...candidate, name, title: name };
}

function accountOptionsFor(file: ReconciliationPreviewFile): AccountOption[] {
    const candidates = [...(file.accountCandidates ?? []), ...(extraAccounts.value[file.kind] ?? [])];
    const seen = new Set<string>();
    const result: AccountOption[] = [];
    for (const candidate of candidates) {
        if (!candidate.accountId || seen.has(candidate.accountId)) {
            continue;
        }
        seen.add(candidate.accountId);
        result.push(normalizeCandidate(candidate));
    }
    return result;
}

function findCandidate(file: ReconciliationPreviewFile, accountId: string): AccountOption | undefined {
    return accountOptionsFor(file).find((candidate) => candidate.accountId === accountId);
}

function syncAccountTexts(): void {
    const files = preview.value?.files ?? [];
    const next: Record<string, string> = {};
    for (const file of files) {
        if (file.status !== 'ok') {
            continue;
        }
        const selectedId = store.importFileAccounts[file.fileId] || file.accountId || '';
        const candidate = selectedId ? findCandidate(file, selectedId) : undefined;
        next[file.fileId] = candidate?.name ?? '';
        if (file.accountId && !store.importFileAccounts[file.fileId]) {
            store.setImportFileAccount(file.fileId, file.accountId);
        }
    }
    for (const key of Object.keys(accountTexts)) {
        if (!(key in next)) {
            delete accountTexts[key];
        }
    }
    Object.assign(accountTexts, next);
}

function setAccountFieldRef(fileId: string, el: unknown): void {
    if (el instanceof HTMLElement) {
        accountFieldEls.set(fileId, el);
    } else {
        accountFieldEls.delete(fileId);
    }
}

function onAccountValueChange(file: ReconciliationPreviewFile, value: unknown): void {
    const text = typeof value === 'string'
        ? value
        : (value as { name?: string } | null)?.name ?? '';
    accountTexts[file.fileId] = text;
    const matches = accountOptionsFor(file).filter((candidate) => candidate.name === text);
    const match = matches.length === 1 ? matches[0] : undefined;
    store.setImportFileAccount(file.fileId, match ? match.accountId : '');
}

function onAccountBlur(file: ReconciliationPreviewFile): void {
    window.setTimeout(() => {
        if (createAccountOpen.value && creatingFileId.value === file.fileId) {
            return;
        }
        const text = (accountTexts[file.fileId] || '').trim();
        if (!text) {
            return;
        }
        const matches = accountOptionsFor(file).filter((candidate) => candidate.name === text);
        const match = matches.length === 1 ? matches[0] : undefined;
        if (match) {
            store.setImportFileAccount(file.fileId, match.accountId);
            return;
        }
        if (matches.length === 0) {
            openCreateAccount(file);
        }
    }, 200);
}

function openCreateAccount(file: ReconciliationPreviewFile): void {
    creatingFileId.value = file.fileId;
    createAccountActivator.value = accountFieldEls.get(file.fileId);
    createForm.type = AccountType.SingleAccount.type;
    createForm.category = defaultCategoryType(file.kind);
    createForm.name = (accountTexts[file.fileId] || '').trim();
    createForm.currency = userStore.currentUserDefaultCurrency || 'CNY';
    createError.value = '';
    createAccountOpen.value = true;
}

function closeCreateAccount(): void {
    createAccountOpen.value = false;
    creatingFileId.value = '';
    createError.value = '';
}

async function createAccount(): Promise<void> {
    const file = creatingFile.value;
    if (!file) {
        return;
    }
    const name = createForm.name.trim();
    if (!name) {
        createError.value = tt('Account name cannot be blank');
        return;
    }
    if (createForm.type !== AccountType.SingleAccount.type) {
        createError.value = tt('This Source Requires A Single Account');
        return;
    }
    const allowedCategories = compatibleCategoryTypes(file.kind);
    if (!allowedCategories.includes(createForm.category)) {
        createError.value = tt('Account Category Is Not Compatible With This Source');
        return;
    }
    if (store.meta?.accounts.some((account) => account.name === name)) {
        createError.value = tt('An Account With This Name Already Exists');
        return;
    }
    const category = AccountCategory.valueOf(createForm.category);
    if (!category) {
        createError.value = tt('Account Category Is Not Compatible With This Source');
        return;
    }
    creatingSubmitting.value = true;
    createError.value = '';
    try {
        const account = Account.createNewAccount(category, createForm.currency, getCurrentUnixTime());
        account.name = name;
        account.type = createForm.type;
        account.category = category.type;
        account.currency = createForm.currency;
        const reply = await services.addAccount(account.toCreateRequest(generateRandomUUID()));
        const result = reply.data?.result;
        if (!reply.data?.success || !result) {
            const data = reply.data as { errorMessage?: string } | undefined;
            createError.value = data?.errorMessage || tt('Unable To Add Account');
            return;
        }
        const candidate = normalizeCandidate({
            accountId: result.id,
            name: result.name,
            kind: '',
        });
        const current = extraAccounts.value[file.kind] ?? [];
        extraAccounts.value = {
            ...extraAccounts.value,
            [file.kind]: [...current, candidate],
        };
        accountTexts[file.fileId] = candidate.name;
        store.setImportFileAccount(file.fileId, candidate.accountId);
        // Refresh native account metadata/candidates in the background without
        // dropping the current analysis preview or waiting for a re-analysis.
        void store.load();
        closeCreateAccount();
    } catch (error) {
        const candidate = error as { response?: { data?: { errorMessage?: string } }, message?: string } | null;
        createError.value = candidate?.response?.data?.errorMessage || candidate?.message || tt('Unable To Add Account');
    } finally {
        creatingSubmitting.value = false;
    }
}

function isRangeInvalid(fileId: string): boolean {
    const range = store.getImportFileRange(fileId);
    return !!(range.start || range.end) && !isValidFlowRange(range);
}

function setFlowRange(fileId: string, field: 'start' | 'end', event: Event): void {
    store.setImportFileRange(fileId, field, (event.target as HTMLInputElement).value.trim());
}

function requestReupload(fileId: string): void {
    replacingFileId.value = fileId;
    fileInput.value?.click();
}

function onReuploadChange(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files ? input.files[0] : null;
    const fileId = replacingFileId.value;
    input.value = '';
    replacingFileId.value = null;
    if (!file || !fileId) {
        return;
    }
    store.reuploadImportFile(fileId, file);
    store.analyzeImport().then((result) => {
        if (!result.ok && result.error) {
            store.importError = result.error;
        }
    });
}

function confirmAccounts(): void {
    store.confirmImportAccounts().then((result) => {
        if (!result.ok && result.error) {
            store.importError = result.error;
        }
    });
}

watch(() => preview.value?.batchId, () => {
    extraAccounts.value = {};
}, { immediate: true });

watch(() => preview.value?.previewRev, () => {
    syncAccountTexts();
}, { immediate: true });

watch(createAccountOpen, (open) => {
    if (!open) {
        creatingFileId.value = '';
        createError.value = '';
    }
});
</script>

<style scoped>
.flow-range {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
}

.flow-range-input {
    width: 112px;
    height: 30px;
    padding: 0 8px;
    border: 1px solid rgba(0, 0, 0, 0.38);
    border-radius: 4px;
    background: transparent;
    color: rgb(var(--v-theme-on-surface));
    font: inherit;
    font-size: 12px;
}

.flow-range-input:focus {
    outline: none;
    border-color: rgb(var(--v-theme-primary));
}

.flow-range-invalid {
    border-color: rgb(var(--v-theme-error));
}

.flow-range-separator {
    color: rgba(var(--v-theme-on-surface), 0.6);
    font-size: 12px;
}

.account-field {
    min-width: 220px;
}

.account-create-card {
    max-width: calc(100vw - 32px);
}
</style>
