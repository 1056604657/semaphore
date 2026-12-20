<template>
  <EditDialog
    v-model="dialog"
    ref="editor"
    :max-width="cloud ? 1080 : 400"
    :content-class="cloud ? 'run-dialog' : ''"
    :hide-buttons="!!cloud"
    :no-body-paddings="!!cloud"
    :save-button-text="$t(TEMPLATE_TYPE_ACTION_TITLES[template?.type || ''])"
    :title="$t('newTask')"
    @save="closeDialog"
    @close="closeDialog"
    test-id="newTaskDialog"
  >
    <template v-slot:title={}>
      <div v-if="cloud" class="run-heading">
        <span class="run-mark"><v-icon color="white" size="26">mdi-console</v-icon></span>
        <div class="run-title">
          <div><strong :title="template.name">{{ template.name }}</strong>
            <span class="run-app">Ansible</span>
          </div>
          <div class="run-path" :title="template.playbook">{{ template.playbook }}</div>
        </div>
        <CloudSourceMenu v-bind="cloud" @select="$refs.task.openCloud($event)" />
      </div>
      <template v-else>
      <v-icon small class="mr-4">{{ TEMPLATE_TYPE_ICONS[template?.type || ''] }}</v-icon>
      <span class="breadcrumbs__item">{{ templateTitle }}</span>
      <v-icon>mdi-chevron-right</v-icon>
      <span class="breadcrumbs__item">{{ $t('newTask') }}</span>
      </template>
    </template>

    <template v-slot:form="{ onSave, onError, needSave, needReset }">
      <TaskForm
        v-if="dialog" ref="task"
        :key="template?.id"
        @cloud="cloud = $event"
        @cancel="$refs.editor.close()"
        :project-id="projectId"
        item-id="new"
        :template="template"
        @save="onSave"
        @error="onError"
        :need-save="needSave"
        :need-reset="needReset"
        :source-task="sourceTask"
        :can-read="canRead"
      />
    </template>
  </EditDialog>
</template>
<style lang="scss" src="./cloudTask.scss"></style>
<script>
import { TEMPLATE_TYPE_ACTION_TITLES, TEMPLATE_TYPE_ICONS } from '@/lib/constants';
import { createPreviewCache } from '@/lib/bccStream';
import CloudSourceMenu from './CloudSourceMenu.vue';
import TaskForm from './TaskForm.vue';
import EditDialog from './EditDialog.vue';

import EventBus from '../event-bus';

export default {
  components: {
    CloudSourceMenu,
    TaskForm,
    EditDialog,
  },
  provide() { return { bccPreview: createPreviewCache() }; },
  props: {
    value: Boolean,
    projectId: Number,
    template: Object,
    sourceTask: Object,
    canRead: Boolean,
  },
  data() {
    return {
      dialog: false,
      cloud: false,
      TEMPLATE_TYPE_ACTION_TITLES,
      TEMPLATE_TYPE_ICONS,
    };
  },
  watch: {
    async dialog(val) {
      if (!val) this.cloud = false;
      this.$emit('input', val);
    },

    async value(val) {
      this.dialog = val;
    },
  },

  computed: {
    templateTitle() {
      let res = this.template?.name || '';
      if (res.length > 16) {
        res = `${res.substring(0, 14)}...`;
      }

      return res;
    },
  },

  methods: {
    closeDialog(e) {
      this.dialog = false;
      if (e) {
        EventBus.$emit('i-show-task', {
          taskId: e.item.id,
        });
        this.$emit('save', e);
      }
      this.$emit('close');
    },
  },
};
</script>
