<template>
    <div v-if="view">
        <div class="recon-title">
            <div>
                <h1>{{ tt('Import Configuration') }}</h1>
                <div class="recon-muted">{{ tt('Data Parsing And Account Mapping') }}</div>
            </div>
        </div>

        <v-card variant="outlined" class="mb-3">
            <v-card-title>{{ tt('Account Mapping') }}</v-card-title>
            <v-card-text>
                <div v-if="settings.bindings.length === 0" class="recon-muted">{{ tt('No Account Binding Yet') }}</div>
                <div class="recon-row" v-for="b in settings.bindings" :key="b.label">
                    <div>{{ b.label }}</div>
                    <div>{{ b.value }}</div>
                </div>
            </v-card-text>
        </v-card>

        <v-alert type="info" variant="tonal">
            {{ tt('Parsing Templates And Business Rules Will Be Available In Future') }}
        </v-alert>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';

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
</script>
