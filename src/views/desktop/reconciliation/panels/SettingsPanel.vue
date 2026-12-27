<template>
    <div v-if="view">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Account Binding And Categories') }}</h1>
                <div class="recon-muted">{{ tt('Sample binding scope; future suggestions only') }}</div>
            </div>
            <v-spacer />
            <v-btn variant="text" @click="store.go('home')">{{ tt('Back To Home') }}</v-btn>
        </div>

        <v-card variant="outlined" class="mb-3">
            <v-card-title>{{ tt('Account Mapping') }}</v-card-title>
            <v-card-text>
                <div class="recon-row" v-for="b in settings.bindings" :key="b.label">
                    <div>{{ b.label }}</div>
                    <div>{{ b.value }}</div>
                </div>
                <div class="recon-row">
                    <div>{{ settings.thirdParty.label }}</div>
                    <div v-if="settings.thirdParty.value">{{ settings.thirdParty.value }}</div>
                    <v-btn v-else size="small" color="primary" variant="flat" @click="bindOpen = true">{{ tt('Confirm Binding') }}</v-btn>
                </div>
            </v-card-text>
        </v-card>

        <v-card variant="outlined" class="mb-3">
            <v-card-title>{{ tt('Merchant Rules') }} · {{ tt('Takes Effect In Future') }}</v-card-title>
            <v-card-text>
                <div v-if="settings.rules.length === 0" class="recon-muted">{{ tt('Edit category in transaction details and check use in future to create a rule') }}</div>
                <div class="recon-row" v-for="r in settings.rules" :key="r.merchant">
                    <div>{{ r.merchant }}</div>
                    <div class="d-flex align-center ga-2">
                        <span>{{ r.category }}</span>
                        <v-btn size="small" variant="text" @click="store.removeRule(r.merchant)">{{ tt('Disable') }}</v-btn>
                    </div>
                </div>
            </v-card-text>
        </v-card>

        <v-card variant="outlined">
            <v-card-text>
                <div class="recon-row">
                    <div>{{ tt('Model Suggestion') }}</div>
                    <div class="recon-muted">{{ tt('Off') }}</div>
                </div>
                <div class="recon-row">
                    <div>{{ tt('Month-End Valuation Reminder') }}</div>
                    <v-btn size="small" variant="outlined" @click="store.toggleSuggestion()">
                        {{ settings.modelSuggestionOff ? tt('Off · Enable') : tt('On · Disable') }}
                    </v-btn>
                </div>
            </v-card-text>
        </v-card>

        <v-dialog v-model="bindOpen" max-width="420">
            <v-card>
                <v-card-title>{{ tt('Confirm Binding') }}</v-card-title>
                <v-card-text>{{ tt('From 0401 map to CITIC Securities; history unchanged') }}</v-card-text>
                <v-card-actions>
                    <v-spacer />
                    <v-btn variant="text" @click="bindOpen = false">{{ tt('Cancel') }}</v-btn>
                    <v-btn color="primary" variant="flat" @click="doBind">{{ tt('Confirm') }}</v-btn>
                </v-card-actions>
            </v-card>
        </v-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const view = computed(() => store.view);
const settings = computed(() => view.value?.settings ?? {
    bindings: [],
    thirdParty: { label: '', bound: false, value: null, broker: '' },
    rules: [],
    modelSuggestionOff: false,
});

const bindOpen = ref<boolean>(false);

function doBind(): void {
    bindOpen.value = false;
    store.bindBroker();
}
</script>
