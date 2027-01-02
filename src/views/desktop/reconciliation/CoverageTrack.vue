<template>
    <div>
        <div class="recon-track" :aria-label="`${month} coverage`">
            <i :key="day" :class="{ miss: isMissing(day) }" v-for="day in days" />
        </div>
        <div class="d-flex justify-space-between recon-muted" v-if="showLabels">
            <span>{{ formatDaySlash(month, 1) }}</span>
            <span>{{ formatDaySlash(month, Math.min(15, days)) }}</span>
            <span>{{ formatDaySlash(month, days) }}</span>
        </div>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { formatDaySlash } from '@/lib/reconciliationWorkspace.ts';

const props = defineProps<{
    gaps: [number, number][];
    showLabels?: boolean;
    month?: number;
    dayCount?: number;
}>();

const month = computed<number>(() => props.month || 3);
const days = computed<number>(() => props.dayCount || 31);

const gapSet = computed<Set<number>>(() => {
    const set = new Set<number>();
    for (const [start, end] of props.gaps) {
        for (let d = start; d <= end; d++) {
            set.add(d);
        }
    }
    return set;
});

function isMissing(day: number): boolean {
    return gapSet.value.has(day);
}
</script>
