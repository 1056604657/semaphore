<template>
  <div class="daily">
    <v-btn outlined color="primary" data-testid="daily-settings" @click="open">
      <v-icon left small>mdi-calendar-clock</v-icon>{{ t('plan') }}
    </v-btn>
    <v-dialog v-model="dialog" max-width="820" scrollable>
      <v-card class="daily-plan">
        <v-card-title>
          {{ t('plan') }}
          <v-spacer /><v-btn icon :title="$t('assets.close')" @click="dialog = false">
            <v-icon>mdi-close</v-icon>
          </v-btn>
        </v-card-title>
        <v-card-text>
          <v-progress-linear v-if="loading" indeterminate />
          <v-alert v-if="error" type="error" text>{{ t(error) }}</v-alert>
          <template v-if="plan">
            <p>{{ t('timing') }}</p>
            <div class="step" v-for="(timer, i) in plan.timers" :key="i">
              <v-switch dense hide-details inset v-model="timer.enabled" class="mt-0"
                :aria-label="t('step' + i)" :disabled="active" />
              <div>
                <strong>{{ t('step' + i) }}</strong>
                <small>{{ t('note' + i) }}</small>
              </div>
              <v-text-field type="time" dense outlined hide-details v-model="timer.time"
                :disabled="active || !timer.enabled" :aria-label="t('step' + i)" />
              <div class="status">
                <span v-if="plan.steps[i].status" :class="'state-' + plan.steps[i].status">
                  {{ t(plan.steps[i].status) }}
                </span>
                <span v-else>—</span>
                <small>{{ plan.steps[i].day }}</small>
                <small v-if="plan.steps[i].tasks">#{{ plan.steps[i].tasks.join(', #') }}</small>
              </div>
            </div>
            <template v-if="plan.timers[2].enabled">
              <v-select v-model="plan.templates" class="mt-4" outlined dense multiple
                small-chips :items="templates" :label="t('scope')" :disabled="active"
                :hint="t('binding')" persistent-hint />
              <v-alert text type="info" class="mt-4">{{ t('readOnly') }}</v-alert>
            </template>
            <v-alert text type="warning" v-if="active">{{ t('active') }}</v-alert>
            <v-alert text type="warning" v-else-if="!valid">{{ t('order') }}</v-alert>
          </template>
        </v-card-text>
        <v-card-actions class="px-6 pb-5">
          <v-btn text :disabled="loading" @click="open">{{ t('reload') }}</v-btn>
          <v-spacer />
          <v-btn text @click="dialog = false">{{ $t('assets.close') }}</v-btn>
          <v-btn depressed color="primary" :loading="saving" data-testid="daily-save"
            :disabled="!valid || active || loading" @click="save">{{ t('save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <v-snackbar v-model="saved" color="success">{{ t('saved') }}</v-snackbar>
  </div>
</template>

<script>
import axios from 'axios';
import PermissionsCheck from '@/components/PermissionsCheck';
import { USER_PERMISSIONS } from '@/lib/constants';

export default {
  mixins: [PermissionsCheck],
  props: { url: String, projectId: Number },
  data() {
    return {
      loading: false,
      dialog: false,
      saved: false,
      saving: false,
      plan: null,
      error: '',
      revision: 0,
      templates: [],
    };
  },
  computed: {
    active() {
      return this.plan && this.plan.steps.some((s) => ['running', 'queued'].includes(s.status));
    },
    valid() {
      if (!this.plan) return false;
      const { timers, templates } = this.plan;
      if (timers[2].enabled && !templates.length) return false;
      const times = timers.filter((t) => t.enabled).map((t) => t.time);
      return times.every((time, i) => time && (!i || times[i - 1] < time));
    },
  },
  methods: {
    t(k) { return this.$t(`daily.${k}`); },
    async open() {
      this.dialog = true;
      this.loading = true;
      this.error = '';
      this.plan = null;
      const root = `/api/project/${this.projectId}`;
      try {
        const [{ data }, { data: inventories }, { data: templates }] = await Promise.all([
          axios.get(`${this.url}/daily`),
          axios.get(`${root}/inventory?app=ansible`),
          axios.get(`${root}/templates?app=ansible`),
        ]);
        const live = (inventories || []).filter((i) => i.type === 'bcc'
          && !JSON.parse(i.inventory).demo);
        this.templates = (templates || []).filter((tpl) => live.some(
          (i) => i.id === tpl.inventory_id,
        ) && tpl.playbook.split('/').pop() === 'inspection.yml'
          && this.can(USER_PERMISSIONS.runProjectTasks, tpl)).map((tpl) => ({
          text: `${tpl.name} · ${live.find((i) => i.id === tpl.inventory_id).name}`,
          value: tpl.id,
        }));
        this.plan = data.plan;
        this.revision = data.revision;
      } catch {
        this.error = 'loadError';
      } finally {
        this.loading = false;
      }
    },
    async save() {
      this.saving = true;
      this.error = '';
      try {
        const { timers, templates } = this.plan;
        await axios.put(`${this.url}/daily`, { timers, templates, revision: this.revision });
        this.dialog = false;
        this.saved = true;
      } catch (e) {
        this.error = e.response && e.response.status === 409 ? 'conflict' : 'saveError';
      } finally {
        this.saving = false;
      }
    },
  },
};
</script>

<style scoped lang="scss">
.daily-plan {
  .step {
    display:grid; grid-template-columns:54px 1fr 150px 108px; align-items:center;
    padding:14px 0; border-top:1px solid var(--ops-edge); gap:12px;
  }
  strong { color:var(--ops-ink); font-size:15px; }
  small { display:block; color:var(--ops-muted); font-size:13px; margin-top:4px; }
  .status { text-align:right; overflow-wrap:anywhere; color:var(--ops-accent); }
  .state-success { color:var(--ops-ink); }
  .state-failed, .state-permission, .state-partial,
  .state-timeout, .state-missed, .state-feedUnavailable { color:#c45e27; }
}
</style>
