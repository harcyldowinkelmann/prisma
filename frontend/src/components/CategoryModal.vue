<template>
  <v-dialog v-model="isOpen" max-width="500px" :persistent="saving">
    <v-card class="bg-surface">
      <v-card-title class="text-h5 font-weight-bold pa-4 pb-2">
        {{ editingCategory ? 'Edit Column' : 'Add New Column' }}
      </v-card-title>
      <v-card-text class="pa-4">
        <v-form ref="formRef" @submit.prevent="save">
          <v-text-field
            v-model="form.name"
            label="Column Name"
            variant="outlined"
            density="comfortable"
            class="mb-4"
            :rules="[name => !!name?.trim() || 'Name is required']"
          ></v-text-field>

          <div class="text-subtitle-2 mb-2">Column Type (Math Nature)</div>
          <v-radio-group v-model="form.type" inline :rules="[v => !!v || 'Type is required']">
            <v-radio label="Income (Adds to balance)" :value="1" color="success"></v-radio>
            <v-radio label="Expense (Subtracts from balance)" :value="-1" color="error"></v-radio>
          </v-radio-group>
        </v-form>
        <v-alert v-if="typeChanged" type="warning" variant="tonal" density="compact" class="mt-3">
          The new type applies to existing transactions and recurring rules. Reconciled transactions will need to be reconciled again.
          <div v-if="form.type === 1">Changing an expense column to income also removes its budgets.</div>
        </v-alert>
        <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact" class="mt-3">
          {{ errorMessage }}
        </v-alert>
      </v-card-text>
      <v-card-actions class="pa-4 pt-0">
        <v-spacer></v-spacer>
        <v-btn color="error" variant="text" :disabled="saving" @click="close">Cancel</v-btn>
        <v-btn color="primary" variant="elevated" :loading="saving" @click="save">
          {{ editingCategory ? 'Save Changes' : 'Save Column' }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup>
import { computed, reactive, ref } from 'vue';
import { AddCategory, UpdateCategory } from '../../wailsjs/go/main/App';

const emit = defineEmits(['saved']);
const isOpen = ref(false);
const formRef = ref(null);
const editingCategory = ref(null);
const saving = ref(false);
const errorMessage = ref('');

const form = reactive({
  name: '',
  type: -1
});

const typeChanged = computed(() => editingCategory.value && editingCategory.value.type !== form.type);

const open = (category = null) => {
  editingCategory.value = category;
  form.name = category?.name ?? '';
  form.type = category?.type ?? -1;
  errorMessage.value = '';
  isOpen.value = true;
};

const close = () => {
  isOpen.value = false;
};

const save = async () => {
  if (saving.value) return;
  saving.value = true;
  errorMessage.value = '';

  try {
    const { valid } = await formRef.value.validate();
    if (!valid) return;

    const name = form.name.trim();
    if (editingCategory.value) {
      await UpdateCategory(editingCategory.value.uuid, name, form.type);
    } else {
      await AddCategory(name, form.type);
    }
    emit('saved');
    close();
  } catch (error) {
    console.error('Failed to save column:', error);
    errorMessage.value = 'Could not save the column. ' + String(error);
  } finally {
    saving.value = false;
  }
};

defineExpose({ open });
</script>
