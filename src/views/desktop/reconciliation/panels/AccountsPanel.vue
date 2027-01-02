<template>
    <div v-if="view">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Account Management') }}</h1>
                <div class="recon-muted">{{ meta?.period }} · {{ tt('Account Balances') }}</div>
            </div>
            <v-spacer />
            <v-btn variant="outlined" @click="store.go('coverage')">{{ tt('Statement Coverage') }}</v-btn>
        </div>

        <v-alert type="info" variant="tonal" class="mb-3">
            <div class="font-weight-medium mb-1">{{ tt('Enter Statement From Account') }}</div>
            <div class="recon-muted">{{ tt('Current balance includes next month changes; when baseline is missing, balance is not shown but manual entries remain visible') }}</div>
        </v-alert>

        <div class="recon-tools">
            <v-btn variant="outlined" @click="store.go('invest')">{{ tt('Investment Management') }}</v-btn>
            <v-btn variant="outlined" @click="store.go('settings')">{{ tt('Account Binding And Rules') }}</v-btn>
        </div>

        <v-card variant="outlined" class="mb-3">
            <v-card-title>{{ tt('Other Accounts') }}</v-card-title>
            <v-card-text>
                <div class="recon-row">
                    <div>{{ tt('Huabei') }}</div>
                    <div class="recon-muted">{{ tt('No Statement Pending') }}</div>
                </div>
                <div class="recon-row cursor-pointer" @click="store.go('invest')">
                    <div>
                        <div class="font-weight-medium">{{ tt('Investment Market Value') }}</div>
                        <div class="recon-muted">{{ tt('Includes 6 accounts such as TianTian Fund') }}</div>
                    </div>
                    <v-btn variant="text">{{ tt('View Snapshot') }}</v-btn>
                </div>
            </v-card-text>
        </v-card>

        <v-card variant="outlined">
            <v-card-title>{{ tt('Account Balances') }}</v-card-title>
            <v-card-text>
                <div class="recon-row cursor-pointer" :key="a.index" v-for="a in view.accounts" @click="openAccount(a.index)">
                    <div class="d-flex align-center ga-3">
                        <v-avatar size="36" variant="tonal" color="primary">{{ a.short }}</v-avatar>
                        <div>
                            <div class="font-weight-medium">{{ a.name }}</div>
                            <div class="recon-muted">{{ accountSubtitle(a) }}</div>
                        </div>
                    </div>
                    <div class="text-right d-flex flex-column align-end">
                        <div class="recon-amount">{{ tt('Current') }} {{ formatMoney(a.current) }}</div>
                        <div class="recon-muted">{{ tt('Closing Voucher') }} {{ formatMoney(a.anchor) }}</div>
                        <v-chip size="x-small" class="mt-1" :color="ACCOUNT_STATUS_COLOR[a.statusKey]">{{ tt(ACCOUNT_STATUS_TEXT_KEY[a.statusKey]) }}</v-chip>
                    </div>
                </div>
            </v-card-text>
        </v-card>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import {
    ACCOUNT_STATUS_COLOR,
    ACCOUNT_STATUS_TEXT_KEY,
    formatMoney,
    formatSigned,
} from '@/lib/reconciliationWorkspace.ts';
import type { WorkspaceAccountView } from '@/models/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const view = computed(() => store.view);
const meta = computed(() => store.meta);

function accountSubtitle(a: WorkspaceAccountView): string {
    if (a.index === 3) {
        return tt('Principal Only');
    }
    if (a.index === 4) {
        return tt('Total Debt Shown Positive');
    }
    return `${tt('Net Change')} ${formatSigned(a.net)}`;
}

function openAccount(index: number): void {
    store.accountIndex = index;
    store.go(index === 3 ? 'invest' : 'statement');
}
</script>
