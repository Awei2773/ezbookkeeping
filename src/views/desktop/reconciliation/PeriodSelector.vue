<template>
    <div class="recon-period-selector">
        <v-btn-group color="default" density="comfortable" variant="outlined" divided>
            <v-btn class="button-icon-with-direction" :icon="mdiArrowLeft"
                   :aria-label="tt('Previous Period')" :disabled="store.loading"
                   @click="shiftPeriodBy(-1)" />
            <v-menu v-model="menuOpen" location="bottom" max-height="500">
                <template #activator="{ props }">
                    <v-btn :disabled="store.loading" v-bind="props">{{ periodLabel }}</v-btn>
                </template>
                <v-list :selected="[preset]">
                    <v-list-item :key="item.key" :value="item.key"
                                 :append-icon="preset === item.key ? mdiCheck : undefined"
                                 v-for="item in presets"
                                 @click="selectPreset(item.key)">
                        <v-list-item-title class="cursor-pointer">
                            <div class="d-flex align-center">
                                <span>{{ item.label }}</span>
                            </div>
                        </v-list-item-title>
                    </v-list-item>
                </v-list>
            </v-menu>
            <v-btn class="button-icon-with-direction" :icon="mdiArrowRight"
                   :aria-label="tt('Next Period')" :disabled="store.loading"
                   @click="shiftPeriodBy(1)" />
        </v-btn-group>
        <v-btn density="compact" color="default" variant="text" class="ms-2"
               :aria-label="tt('Refresh')" :icon="true" :loading="store.loading"
               @click="refresh">
            <template #loader>
                <v-progress-circular indeterminate size="20" />
            </template>
            <v-icon :icon="mdiRefresh" size="24" />
            <v-tooltip activator="parent">{{ tt('Refresh') }}</v-tooltip>
        </v-btn>
    </div>

    <v-dialog v-model="customOpen" max-width="360">
        <v-card>
            <v-card-title>{{ tt('Select Month') }}</v-card-title>
            <v-card-text>
                <input type="month" class="recon-month-input recon-period-picker"
                       v-model="customDraft" :disabled="store.loading"
                       :aria-label="tt('Select Month')" style="width: 100%;" />
            </v-card-text>
            <v-card-actions>
                <v-spacer />
                <v-btn variant="text" @click="customOpen = false">{{ tt('Cancel') }}</v-btn>
                <v-btn color="primary" variant="flat"
                       :disabled="!customDraft || store.loading"
                       @click="applyCustomMonth">{{ tt('Apply') }}</v-btn>
            </v-card-actions>
        </v-card>
    </v-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import {
    mdiArrowLeft,
    mdiArrowRight,
    mdiCheck,
    mdiRefresh,
} from '@mdi/js';

import { useI18n } from '@/locales/helpers.ts';
import { useReconciliationWorkspaceStore } from '@/stores/reconciliationWorkspace.ts';
import { resolvePeriodPreset, shiftPeriod } from '@/lib/reconciliationWorkspace.ts';
import type { PeriodPreset } from '@/lib/reconciliationWorkspace.ts';

const { tt } = useI18n();
const store = useReconciliationWorkspaceStore();

const menuOpen = ref<boolean>(false);
const customOpen = ref<boolean>(false);
const customDraft = ref<string>('');

const period = computed<string>(() => store.meta?.period || store.period || '');
const naturalCurrentPeriod = computed<string>(() => store.naturalCurrentPeriod || period.value);
const preset = computed<PeriodPreset>(() => resolvePeriodPreset(period.value, naturalCurrentPeriod.value));
const periodLabel = computed<string>(() => {
    if (preset.value === 'this-month') {
        return tt('This month');
    }
    if (preset.value === 'last-month') {
        return tt('Last month');
    }
    return period.value;
});
const presets = computed<{ key: PeriodPreset; label: string }[]>(() => [
    { key: 'this-month', label: tt('This month') },
    { key: 'last-month', label: tt('Last month') },
    { key: 'custom', label: tt('Custom Month') },
]);

function shiftPeriodBy(delta: number): void {
    void store.shiftCurrentPeriod(delta);
}

function refresh(): void {
    void store.load();
}

function selectPreset(key: PeriodPreset): void {
    menuOpen.value = false;
    if (key === 'custom') {
        customDraft.value = period.value || naturalCurrentPeriod.value;
        customOpen.value = true;
        return;
    }
    const base = store.naturalCurrentPeriod || period.value;
    const target = key === 'this-month' ? base : shiftPeriod(base, -1);
    if (target && target !== period.value) {
        void store.setPeriod(target);
    }
}

function applyCustomMonth(): void {
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(customDraft.value)) {
        return;
    }
    customOpen.value = false;
    void store.setPeriod(customDraft.value);
}
</script>

<style scoped>
.recon-period-selector {
    display: flex;
    align-items: center;
}
</style>
