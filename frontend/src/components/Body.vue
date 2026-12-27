<template>
  <v-card height="100%" class="d-flex flex-column">
    <v-card-title class="d-flex align-center pa-2">
      <v-icon
        v-if="canMoveLeft || canMoveRight"
        icon="mdi-drag-vertical"
        size="small"
        color="grey"
        class="mr-1 column-drag-handle"
        title="Drag to reorder column"
      ></v-icon>
      <span class="text-subtitle-1 font-weight-bold ml-1 text-truncate">{{ title }}</span>
      <v-spacer></v-spacer>
      <v-btn
        v-if="canMoveLeft || canMoveRight"
        icon="mdi-chevron-left"
        variant="text"
        size="x-small"
        :disabled="!canMoveLeft"
        :aria-label="`Move ${title} column left`"
        title="Move column left"
        @click="emit('request-move-left')"
      ></v-btn>
      <v-btn
        v-if="canMoveLeft || canMoveRight"
        icon="mdi-chevron-right"
        variant="text"
        size="x-small"
        :disabled="!canMoveRight"
        :aria-label="`Move ${title} column right`"
        title="Move column right"
        @click="emit('request-move-right')"
      ></v-btn>
      <v-menu location="bottom end">
        <template #activator="{ props: menuProps }">
          <v-btn
            v-bind="menuProps"
            icon="mdi-filter"
            variant="text"
            size="small"
            :color="paymentFilter === 'all' ? 'grey' : 'primary'"
            :aria-label="`Filter ${title} by payment status`"
            title="Filter by payment status"
          ></v-btn>
        </template>
        <v-list density="compact">
          <v-list-item
            v-for="option in paymentFilterOptions"
            :key="option.value"
            :title="option.title"
            :active="paymentFilter === option.value"
            @click="paymentFilter = option.value"
          ></v-list-item>
        </v-list>
      </v-menu>
      <v-btn
        icon="mdi-pencil"
        variant="text"
        size="small"
        :aria-label="`Edit ${title} column`"
        title="Edit column"
        @click="emit('request-edit-column')"
      ></v-btn>
      <v-btn
        icon="mdi-eye-off"
        variant="text"
        size="small"
        color="error"
        :aria-label="`Archive ${title} column`"
        title="Archive column"
        @click="emit('request-archive-column')"
      ></v-btn>
      
      <v-btn
        icon="mdi-plus-box"
        variant="text"
        size="small"
        color="primary"
        @click="onAddClick"
      ></v-btn>
    </v-card-title>

    <v-divider></v-divider>

    <v-card-text class="pa-0 flex-grow-1 overflow-y-auto" style="min-height: 150px; max-height: 500px;">
      <div v-if="!visibleItems.length" class="pa-4 text-caption text-disabled text-center">
        {{ paymentFilter === 'all' ? t('column.noTransactions') : t('column.noFilteredTransactions') }}
      </div>

      <v-expansion-panels v-else variant="accordion" class="custom-panels" multiple>
        <v-expansion-panel v-for="(item, index) in visibleItems" :key="item?.id || index">
          <v-expansion-panel-title>
            <div class="d-flex align-center w-100 pe-2 ga-2">
              <v-btn
                :icon="item?.is_paid ? 'mdi-check-circle' : 'mdi-clock-outline'"
                :color="item?.is_paid ? 'success' : 'warning'"
                variant="text"
                size="x-small"
                density="compact"
                :aria-label="item?.is_paid ? `Mark ${item?.description || 'transaction'} as pending` : `Mark ${item?.description || 'transaction'} as paid`"
                :title="item?.is_paid ? 'Mark as pending' : 'Mark as paid'"
                @click.stop="onTogglePaidClick(item)"
              ></v-btn>
              <div class="flex-grow-1" style="min-width: 0;">
                <div class="d-flex justify-space-between align-center ga-2">
                  <div class="text-body-1 text-truncate">{{ item?.description || 'No description' }}</div>
                  <div class="text-body-2 font-weight-bold text-no-wrap">
                    {{ formatMoney(item?.amount_cents || 0) }}
                  </div>
                </div>
                <div class="text-caption text-disabled">{{ formatDate(item?.date) }}</div>
              </div>
            </div>
          </v-expansion-panel-title>
          
          <v-expansion-panel-text>
            <v-row dense class="text-caption mt-2">
              <v-col cols="6" v-if="item?.subcategory"><strong>Subcategory:</strong> {{ item.subcategory }}</v-col>
              <v-col cols="6" v-if="item?.payment_method"><strong>Payment:</strong> {{ item.payment_method }}</v-col>
            </v-row>
            <v-row dense class="text-caption">
              <v-col cols="6"><strong>Status:</strong> {{ item?.is_paid ? t('column.paid') : t('column.pending') }}</v-col>
              <v-col cols="6"><strong>Date:</strong> {{ formatDate(item?.date) }}</v-col>
            </v-row>
            <v-row v-if="item?.installments || item?.tags" dense class="text-caption">
              <v-col cols="6" v-if="item?.installments"><strong>Installments:</strong> {{ item.installments }}</v-col>
              <v-col cols="6" v-if="item?.tags"><strong>Tags:</strong> {{ item.tags }}</v-col>
            </v-row>
            <v-divider class="my-2"></v-divider>
            <div class="d-flex justify-end">
              <v-btn size="small" variant="text" color="primary" prepend-icon="mdi-pencil" @click.stop="onEditClick(item)">{{ t('common.edit') }}</v-btn>
              <v-btn size="small" variant="text" color="error" prepend-icon="mdi-eye-off" @click.stop="onInactivateClick(item)">{{ t('common.archive') }}</v-btn>
            </div>
          </v-expansion-panel-text>
        </v-expansion-panel>
      </v-expansion-panels>
    </v-card-text>

    <v-divider></v-divider>

    <v-card-actions class="pa-4 bg-surface-light">
      <strong>{{ paymentFilter === 'all' ? t('column.total') : t('column.filteredTotal') }}</strong>
      <v-spacer></v-spacer>
      <strong>{{ formatMoney(totalValue) }}</strong>
    </v-card-actions>
  </v-card>
</template>

<script setup>
import { computed, ref } from 'vue';
import { formatCurrencyFromCents } from '../utils/currency';
import { formatDisplayDate, t } from '../utils/i18n';

const props = defineProps({
  title: {
    type: String,
    required: true,
  },
  items: {
    type: Array,
    default: () => [],
  },
  currencyCode: {
    type: String,
    default: 'USD',
  },
  canMoveLeft: {
    type: Boolean,
    default: false,
  },
  canMoveRight: {
    type: Boolean,
    default: false,
  },
});

const emit = defineEmits(['request-add', 'request-edit', 'request-inactivate', 'request-toggle-paid', 'request-edit-column', 'request-archive-column', 'request-move-left', 'request-move-right']);

const safeItems = computed(() => {
  if (!props.items || !Array.isArray(props.items)) return [];
  return props.items.filter(i => i != null);
});

const paymentFilterOptions = computed(() => [
  { title: t('column.allTransactions'), value: 'all' },
  { title: t('column.paid'), value: 'paid' },
  { title: t('column.pending'), value: 'pending' },
]);
const paymentFilter = ref('all');
const visibleItems = computed(() => {
  if (paymentFilter.value === 'all') return safeItems.value;
  return safeItems.value.filter(item => Boolean(item.is_paid) === (paymentFilter.value === 'paid'));
});

function onAddClick() {
  emit('request-add', props.title)
}

function onEditClick(item) {
  if (item) emit('request-edit', item)
}

function onInactivateClick(item) {
  if (item && item.id) emit('request-inactivate', item.id)
}

function onTogglePaidClick(item) {
  if (item && item.id) emit('request-toggle-paid', item)
}

const totalValue = computed(() => {
  return visibleItems.value.reduce((acc, item) => acc + (item.amount_cents || 0), 0)
});

function formatMoney(valueCents) {
  return formatCurrencyFromCents(valueCents, props.currencyCode);
}

function formatDate(isoDate) {
  return formatDisplayDate(isoDate);
}
</script>

<style scoped>
.column-drag-handle {
  cursor: grab;
}

:deep(.v-expansion-panel-title__icon) {
  align-self: flex-start;
  margin-top: 2px;
}
</style>
