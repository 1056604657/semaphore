<template>
  <v-form
    ref="form"
    lazy-validation
    v-model="formValid"
    v-if="isLoaded()"
    @submit.prevent="(!hasPicker || targetMode === 'native') && save()"
    :class="{ 'run-layout': cloud }"
  >
    <div :class="{ 'run-body': cloud }">
    <div :class="{ 'run-settings': cloud }">
    <h3 v-if="cloud" class="run-section">
      <v-icon size="19">mdi-tune-variant</v-icon>{{ $t('bcc.settings') }}
    </h3>
    <v-alert
      :value="formError"
      color="error"
      class="pb-2"
    >{{ formError }}
    </v-alert>

    <v-alert
      color="blue"
      dark
      dismissible
      dense
      @input="item.commit_hash=null"
      v-model="hasCommit"
      class="overflow-hidden mt-2"
    >
      <div
        style="font-weight: bold;"
      >
        <v-icon small>mdi-source-fork</v-icon>
        {{ (item.commit_hash || '').substr(0, 10) }}
      </div>
      <div v-if="sourceTask && sourceTask.commit_message">
        {{ sourceTask.commit_message.substring(0, 50) }}
      </div>
    </v-alert>

    <v-autocomplete
      v-if="buildTasks != null && template.type === 'deploy'"
      v-model="item.build_task_id"
      :label="$t('buildVersion')"
      :items="buildTasks"
      item-value="id"
      :item-text="(itm) => getTaskMessage(itm)"
      :rules="[v => !!v || $t('build_version_required')]"
      required
      :disabled="formSaving"
      outlined
      dense
    />

    <v-skeleton-loader
      v-else-if="template.type === 'deploy'"
      type="card"
      height="54"
      style="margin-bottom: 16px; margin-top: 4px;"
    ></v-skeleton-loader>

    <label v-if="cloud" class="run-note" for="task-note">
      {{ $t('bcc.note') }} <span>{{ $t('bcc.optional') }}</span>
      <textarea rows="3" id="task-note" v-model="item.message"
        :placeholder="$t('bcc.noteHint')"
        :disabled="formSaving" />
    </label>
    <v-text-field
      v-else
      v-model="item.message"
      :label="$t('messageOptional')"
      :disabled="formSaving"
      outlined
      dense
    />

    <div v-for="(v) in template.survey_vars || []" :key="v.name">

      <v-text-field
        v-if="v.type === 'secret'"
        :label="v.title"
        :hint="v.description"
        v-model="editedSecretEnvironment[v.name]"
        :required="v.required"
        class="masked-secret-input"
        :rules="[
            val => !v.required || !!val || v.title + $t('isRequired'),
          ]"
        outlined
        dense
      />

      <v-select
        clearable
        v-else-if="v.type === 'enum' || v.type === 'select'"
        :label="v.title + (v.required ? ' *' : '')"
        :hint="v.description"
        v-model="editedEnvironment[v.name]"
        :required="v.required"
        :rules="[
          val => !v.required || (Array.isArray(val) ? val.length > 0 : val != null)
          || v.title + ' ' + $t('isRequired')
        ]"
        :items="v.values"
        item-text="name"
        item-value="value"
        outlined
        dense
        :multiple="v.type === 'select'"
        :chips="v.type === 'select'"
      >
      <template v-if="v.type === 'select'" v-slot:selection="{ item, index }">
        <v-chip
          small
          close
          @click:close="deleteItem(v.name, index)"
        >
          {{ item && item.name ? item.name : String(item) }}
        </v-chip>
      </template>
    </v-select>

      <v-textarea
        v-else-if="v.type === 'text'"
        :label="v.title + (v.required ? ' *' : '')"
        :hint="v.description"
        v-model="editedEnvironment[v.name]"
        :required="v.required"
        :rules="[
          val => !v.required || !!val || v.title + ' ' + $t('isRequired'),
        ]"
        rows="3"
        auto-grow
        outlined
        dense
      />

      <v-text-field
        v-else
        :label="v.title + (v.required ? ' *' : '')"
        :hint="v.description"
        v-model="editedEnvironment[v.name]"
        :required="v.required"
        :rules="[
          val => !v.required || !!val || v.title + ' ' + $t('isRequired'),
          val => !val || v.type !== 'int' || /^\d+$/.test(val) ||
          v.title + ' ' + $t('mustBeInteger'),
        ]"
        outlined
        dense
      />
    </div>

    <v-text-field
      v-model="git_branch"
      :label="fieldLabel('branch')"
      outlined
      dense
      required
      :disabled="formSaving"
      v-if="canOverrideBranch"
    />

    <v-autocomplete
      v-model="inventory_id"
      :label="fieldLabel('inventory')"
      :items="inventory"
      item-value="id"
      item-text="name"
      outlined
      dense
      required
      :disabled="formSaving"
      v-if="inventory != null && needInventory"
    ></v-autocomplete>

    <v-skeleton-loader
      v-else-if="needInventory"
      type="card"
      height="46"
      style="margin-bottom: 16px; margin-top: 4px;"
    ></v-skeleton-loader>

    <TaskParamsAnsibleForm
      v-if="template.app === 'ansible'"
      v-model="item.params"
      :key="template.id"
      :cloud="cloud"
      :show-limit="!hasPicker || targetMode === 'native'"
      :app="template.app"
      :template-params="template.task_params || {}"
    />

    <TaskParamsTerraformForm
      v-else-if="['terraform', 'tofu', 'terragrunt'].includes(template.app)"
      v-model="item.params"
      :app="template.app"
      :template-params="template.task_params || {}"
    />

    <ArgsPicker
      v-if="template.allow_override_args_in_task"
      :vars="args"
      title="CLI args"
      @change="setArgs"
    />

    <div v-if="cloud" class="run-user">
      <v-icon size="17">mdi-account-outline</v-icon>{{ $t('bcc.user') }}
      <code>ansible</code>
    </div>
    </div>
    <CloudTargets v-if="hasPicker" ref="picker" :key="template.id"
      @providers="providers = $event"
      :project-id="projectId" :template-id="template.id"
      :targets="targets" :disabled="formSaving"
      @mode="targetMode = $event" @demo="demo = $event" @change="setTargets" />
    </div>
    <footer v-if="cloud" class="run-footer">
      <div class="run-scope" aria-live="polite">
        <v-icon size="19">mdi-layers-triple-outline</v-icon>
        <span v-if="!targets.length">{{ $t('bcc.waiting') }}</span>
        <span v-else>{{ scopeLabel }}</span>
        <span v-if="demo" class="run-demo">{{ $t('bcc.demoOnly') }}</span>
      </div>
      <div class="run-actions">
        <v-btn text :disabled="formSaving" @click="$emit('cancel')">{{ $t('cancel') }}</v-btn>
        <v-btn depressed color="primary" :loading="formSaving"
          :disabled="!canRun" data-testid="editDialog-save" @click="save()">
          <v-icon left size="20">mdi-play</v-icon>
          {{ $t(item.params.dry_run ? 'bcc.runCheck' : 'bcc.run') }}
        </v-btn>
      </div>
    </footer>
  </v-form>
</template>
<script>
/* eslint-disable import/no-extraneous-dependencies,import/extensions */

import CloudTargets from '@/components/CloudTargets.vue';
import { targetScope, selectedProvider, providerOf } from '@/lib/bcc';
import ItemFormBase from '@/components/ItemFormBase';
import axios from 'axios';
import ArgsPicker from '@/components/ArgsPicker.vue';
import AppFieldsMixin from '@/components/AppFieldsMixin';
import TaskParamsAnsibleForm from '@/components/TaskParamsAnsibleForm.vue';
import TaskParamsTerraformForm from '@/components/TaskParamsTerraformForm.vue';

export default {
  mixins: [ItemFormBase, AppFieldsMixin],

  props: {
    template: Object,
    sourceTask: Object,
    // Without read_project nothing is listed to pick from, the template's own values are used.
    canRead: Boolean,
  },

  components: {
    CloudTargets,
    TaskParamsAnsibleForm,
    TaskParamsTerraformForm,
    ArgsPicker,
  },

  data() {
    return {
      targetMode: 'loading',
      providers: ['bcc'],
      demo: false,
      buildTasks: null,
      hasCommit: null,
      editedEnvironment: null,
      editedSecretEnvironment: null,
      cmOptions: {
        tabSize: 2,
        mode: 'application/json',
        lineNumbers: true,
        line: true,
        lint: true,
        indentWithTabs: false,
      },
      inventory: null,
      repository: null,
    };
  },

  computed: {
    hasPicker() {
      return this.template?.app === 'ansible' && !!this.template.task_params?.allow_override_limit;
    },
    cloud() { return this.hasPicker && this.targetMode === 'cloud'; },
    cloudHeader() {
      return this.cloud && {
        providers: this.providers, value: selectedProvider(this.targets), disabled: this.formSaving,
      };
    },
    scopeLabel() {
      return ['hosts', 'accounts', 'regions']
        .map((k) => this.$tc(`bcc.${k}Count`, this.scope[k], { n: this.scope[k] }))
        .join(' · ');
    },
    targets() { return this.item?.params?.bcc_targets || []; },
    scope() { return targetScope(this.targets); },
    canRun() {
      return this.cloud && !this.demo && this.targets.length > 0 && this.targets.length <= 1000
        && this.targets.every((h) => providerOf(h) === 'bcc') && !this.formSaving;
    },

    needInventory() {
      return this.canRead && this.needField('inventory') && this.template.task_params?.allow_override_inventory;
    },

    // A monorepo is shared by every template on the repository's own branch, so
    // the task may not pick one even if the template still says it may.
    canOverrideBranch() {
      return this.needField('allow_override_branch')
        && this.template.allow_override_branch_in_task
        && !this.repository?.monorepo;
    },

    args() {
      let res = this.item.arguments;

      if (res == null) {
        res = this.template.arguments;
      }

      if (res == null) {
        res = '[]';
      }

      return JSON.parse(res);
    },

    app() {
      return this.template.app;
    },

    inventory_id: {
      get() {
        return (this.item || {}).inventory_id || this.template.inventory_id;
      },
      set(newValue) {
        this.item.inventory_id = newValue;
      },
    },

    git_branch: {
      get() {
        return (this.item || {}).git_branch || this.template.git_branch;
      },
      set(newValue) {
        this.item.git_branch = newValue;
      },
    },
  },

  watch: {
    cloudHeader(header) { this.$emit('cloud', header); },
    needReset(val) {
      if (val) {
        if (this.item) {
          this.item.template_id = this.template.id;
        }
        this.buildTasks = null;
        this.inventory = null;
        // this.template = null;
      }
    },

    template(val) {
      if (this.item) {
        this.item.template_id = val?.id;
      }
    },

    sourceTask(val) {
      this.assignItem(val);
    },

    hasCommit(val) {
      if (val == null) {
        this.commit_hash = null;
      }
    },
  },

  created() {
    this.refreshItem();
  },

  methods: {

    openCloud(provider) {
      if (this.cloud && !this.formSaving) this.$refs.picker.open(provider);
    },

    setTargets(targets) {
      this.$set(this.item, 'params', {
        ...this.item.params,
        bcc_targets: targets,
        limit: targets.map((target) => target.hostname),
      });
    },

    setArgs(args) {
      this.item.arguments = JSON.stringify(args || []);
    },

    deleteItem(name, index) {
      if (Array.isArray(this.editedEnvironment?.[name])) {
        this.editedEnvironment[name].splice(index, 1);
      }
    },

    getTaskMessage(task) {
      let buildTask = task;

      while (buildTask.version == null && buildTask.build_task != null) {
        buildTask = buildTask.build_task;
      }

      if (!buildTask) {
        return '';
      }

      return buildTask.version + (buildTask.message ? ` — ${buildTask.message}` : '');
    },

    assignItem(val) {
      const v = val || {};

      if (this.item == null) {
        this.item = {};
      }

      Object.keys(v).forEach((field) => {
        this.$set(this.item, field, field === 'params' ? { ...v[field] } : v[field]);
      });

      this.editedEnvironment = JSON.parse(v.environment || '{}');
      this.editedSecretEnvironment = JSON.parse(v.secret || '{}');
      this.hasCommit = v.commit_hash != null;

      this.normalizeSelectValues();
    },

    isLoaded() {
      return this.item != null && this.template != null;
    },

    beforeSave() {
      if (this.hasPicker && this.targetMode !== 'native'
          && (!this.cloud || this.demo || !this.targets.length || this.targets.length > 1000
            || this.targets.some((h) => providerOf(h) !== 'bcc'))) {
        throw new Error(this.$t('bcc.noRun'));
      }
      this.item.environment = JSON.stringify(this.editedEnvironment);
      this.item.secret = JSON.stringify(this.editedSecretEnvironment);
    },

    refreshItem() {
      this.assignItem(this.sourceTask);

      this.item.template_id = this.template.id;

      if (!this.item.params) {
        this.$set(this.item, 'params', {});
      }

      ['tags', 'limit', 'skip_tags'].forEach((param) => {
        if (!this.item.params[param]) {
          this.item.params[param] = (this.template.task_params || {})[param];
        }
      });
    },

    // The build template may be hidden from the member, then there is nothing to pick from.
    async loadBuildTasks() {
      try {
        return (await axios({
          method: 'get',
          url: `/api/project/${this.projectId}/templates/${this.template.build_template_id}/tasks?status=success&limit=20`,
          responseType: 'json',
        })).data.filter((task) => task.status === 'success');
      } catch (e) {
        if (e.response && e.response.status === 404) {
          return [];
        }
        throw e;
      }
    },

    async afterLoadData() {
      this.refreshItem();

      [
        this.buildTasks,
        this.inventory,
        this.repository,
      ] = await Promise.all([

        this.template.type === 'deploy' ? await this.loadBuildTasks() : [],

        this.needInventory ? (await axios({
          keys: 'get',
          url: this.getInventoryUrl(),
          responseType: 'json',
        })).data : [],

        // The template carries only the repository id, and the monorepo flag
        // decides whether the branch prompt is shown at all.
        this.canRead && this.template.allow_override_branch_in_task ? (await axios({
          keys: 'get',
          url: `/api/project/${this.projectId}/repositories`,
          responseType: 'json',
        })).data.find((r) => r.id === this.template.repository_id) || null : null,
      ]);

      if (this.item.build_task_id == null
        && this.buildTasks.length > 0
        && this.buildTasks.length > 0) {
        this.item.build_task_id = this.buildTasks[0].id;
      }

      ['tags', 'limit', 'skip_tags'].forEach((param) => {
        if (!this.item.params[param]) {
          this.item.params[param] = (this.template.task_params || {})[param];
        }
      });

      const defaultVars = (this.template.survey_vars || [])
        .filter((s) => s.default_value)
        .reduce((res, curr) => ({
          ...res,
          [curr.name]: curr.default_value,
        }), {});

      this.editedEnvironment = {
        ...defaultVars,
        ...this.editedEnvironment,
      };

      this.normalizeSelectValues();
    },

    getInventoryUrl() {
      let res = `/api/project/${this.projectId}/inventory?app=${this.app}`;
      switch (this.app) {
        case 'terraform':
        case 'tofu':
          res += `&template_id=${this.template.id}`;
          break;
        default:
          break;
      }
      return res;
    },

    getItemsUrl() {
      return `/api/project/${this.projectId}/tasks`;
    },

    normalizeSelectValues() {
      if (!this.template || !this.template.survey_vars) return;
      this.template.survey_vars.forEach((sv) => {
        if (sv.type !== 'select') return;
        const cur = this.editedEnvironment[sv.name];
        if (cur == null || cur === '') {
          this.$set(this.editedEnvironment, sv.name, []);
        } else if (!Array.isArray(cur)) {
          this.$set(this.editedEnvironment, sv.name, [cur]);
        }
      });
    },
  },
};
</script>
