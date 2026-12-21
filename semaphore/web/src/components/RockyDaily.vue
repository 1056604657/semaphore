<template>
  <div class="daily">
    <v-btn outlined color="primary" data-testid="daily-settings" @click="open">
      <v-icon left small>mdi-calendar-clock</v-icon>{{ t('plan') }}
    </v-btn>
    <v-dialog v-model="dialog" max-width="960" scrollable>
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
            <div class="explain">
              <div>{{ t('timing') }}<small>{{ t('once') }}</small></div>
              <v-btn outlined color="primary" data-testid="run-all"
                :disabled="locked" @click="choose('all')">
                <v-icon small left>mdi-playlist-play</v-icon>{{ t('all') }}
              </v-btn>
            </div>
            <div class="step" v-for="(timer, i) in plan.timers" :key="i">
              <v-switch dense hide-details inset v-model="timer.enabled" class="mt-0"
                :aria-label="t('step' + i)" :disabled="locked" />
              <div>
                <strong>{{ t('step' + i) }}</strong>
                <small>{{ t('note' + i) }}</small>
              </div>
              <v-text-field type="time" dense outlined hide-details v-model="timer.time"
                :disabled="locked || !timer.enabled" :aria-label="t('step' + i)" />
              <div class="status">
                <template v-if="latest[i].status">
                  <span :class="'state-' + latest[i].status">{{ t(latest[i].status) }}</span>
                  <small>{{ t(latest[i].manual ? 'manual' : 'timer') }}
                    {{ time(latest[i].started) }}</small>
                  <small v-if="latest[i].tasks">#{{ latest[i].tasks.join(', #') }}</small>
                </template>
                <span v-else>—</span>
              </div>
              <v-btn small text color="primary" :disabled="locked" :data-testid="'run-step-' + i"
                :loading="submitting === actions[i]" @click="choose(actions[i])">
                <v-icon small left>mdi-play-outline</v-icon>{{ t('run') }}
              </v-btn>
            </div>
            <template v-if="plan.timers[2].enabled">
              <v-alert text type="warning" v-if="needsSelection">{{ t('reselect') }}</v-alert>
              <v-select v-model="plan.templates" class="mt-4" outlined dense multiple
                small-chips :items="templates" :label="t('scope')" :disabled="locked"
                :hint="t('binding')" persistent-hint />
              <v-alert text type="info" class="mt-4">{{ t('readOnly') }}</v-alert>
            </template>
            <v-alert text type="warning" v-if="active">{{ t('active') }}</v-alert>
            <v-alert text type="warning" v-else-if="!valid">{{ t('order') }}</v-alert>
          </template>
        </v-card-text>
        <v-card-actions class="px-6 pb-5">
          <v-btn text :disabled="loading || !!submitting" @click="open">{{ t('reload') }}</v-btn>
          <v-spacer />
          <v-btn text @click="dialog = false">{{ $t('assets.close') }}</v-btn>
          <v-btn depressed color="primary" :loading="saving" data-testid="daily-save"
            :disabled="!valid || locked" @click="save">{{ t('save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <v-dialog v-model="confirm" max-width="640" :persistent="!!submitting">
      <v-card class="daily-confirm">
        <v-card-title>{{ t(action === 'all' ? 'all' : 'step2') }}</v-card-title>
        <v-card-text>
          <p v-if="action === 'all'">{{ t('sequence') }}</p>
          <v-select v-model="selected" outlined multiple small-chips :items="templates"
            :label="t('scope')" :hint="t('binding')" persistent-hint :disabled="!!submitting" />
          <v-alert text type="warning" class="mt-4">{{ t('confirm') }}</v-alert>
          <p v-if="!templates.length">{{ t('missing') }}</p>
          <v-alert v-if="error" type="error" text>{{ t(error) }}</v-alert>
        </v-card-text>
        <v-card-actions class="px-6 pb-5">
          <v-spacer />
          <v-btn text :disabled="!!submitting" @click="confirm = false">{{ t('cancel') }}</v-btn>
          <v-btn color="primary" depressed :loading="!!submitting" data-testid="confirm-run"
            :disabled="!selected.length || active" @click="run">{{ t('proceed') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <v-snackbar v-model="saved" color="success">{{ t('saved') }}</v-snackbar>
  </div>
</template>

<script>
import axios from 'axios';
import isSystemCheck from '@/lib/systemCheck';
import PermissionsCheck from '@/components/PermissionsCheck';
import { USER_PERMISSIONS } from '@/lib/constants';

export default {
  mixins: [PermissionsCheck],
  props: { url: String, projectId: Number },
  data() {
    return {
      actions: ['feed', 'assets', 'inspection', 'report'],
      action: '',
      selected: [],
      confirm: false,
      needsSelection: false,
      submitting: '',
      poller: null,
      sequence: 0,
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
  beforeDestroy() {
    this.sequence += 1;
    clearTimeout(this.poller);
  },
  computed: {
    locked() { return this.active || this.loading || this.saving || !!this.submitting; },
    latest() {
      if (!this.plan) return [];
      const { steps, manual } = this.plan;
      return steps.map((step, i) => {
        const run = manual && manual.steps[i];
        if (!run || !run.status || (step.started || 0) > (run.started || manual.requested)) {
          return step;
        }
        return { ...run, manual: true };
      });
    },
    active() {
      if (!this.plan) return false;
      const { steps, manual } = this.plan;
      return [...steps, ...(manual ? manual.steps : [])]
        .some((s) => ['pending', 'running', 'queued'].includes(s.status));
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
    time(ms) {
      if (!ms) return '';
      return new Date(ms + 8 * 3600000).toISOString().slice(5, 16).replace('T', ' ');
    },
    choose(action) {
      if (this.locked) return;
      this.error = '';
      this.action = action;
      if (action === 'all' || action === 'inspection') {
        this.selected = (this.plan.templates || [])
          .filter((id) => this.templates.some((tpl) => tpl.value === id));
        this.confirm = true;
      } else {
        this.run();
      }
    },
    async run() {
      if (this.locked) return;
      const action = this.action;
      this.submitting = action;
      this.error = '';
      const seq = this.sequence;
      try {
        await axios.post(`${this.url}/daily/run`, {
          action,
          revision: this.revision,
          confirm: this.confirm,
          templates: this.confirm ? this.selected : [],
        });
        if (seq !== this.sequence) return;
        this.confirm = false;
        await this.status(seq);
      } catch (e) {
        this.error = e.response && e.response.status === 409 ? 'conflict' : 'runError';
      } finally {
        this.submitting = '';
      }
    },
    async status(seq) {
      try {
        const { data } = await axios.get(`${this.url}/daily`);
        if (seq !== this.sequence) return;
        this.revision = data.revision;
        this.plan = { ...data.plan, timers: this.plan.timers, templates: this.plan.templates };
        this.error = '';
        if (!this.active) {
          this.$emit('completed');
          return;
        }
      } catch {
        if (seq !== this.sequence) return;
        this.error = 'loadError';
      }
      this.poll(seq);
    },
    poll(seq) {
      clearTimeout(this.poller);
      this.poller = setTimeout(() => this.status(seq), 3000);
    },
    async open() {
      clearTimeout(this.poller);
      this.sequence += 1;
      const seq = this.sequence;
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
        if (seq !== this.sequence) return;
        const live = (inventories || []).filter((i) => i.type === 'bcc'
          && !JSON.parse(i.inventory).demo);
        this.templates = (templates || []).filter((tpl) => live.some(
          (i) => i.id === tpl.inventory_id && !i.runner_tag,
        ) && isSystemCheck(tpl)
          && this.can(USER_PERMISSIONS.runProjectTasks, tpl)).map((tpl) => ({
          text: `${tpl.name} · ${live.find((i) => i.id === tpl.inventory_id).name}`,
          value: tpl.id,
        }));
        const configured = data.plan.templates || [];
        const available = configured.filter((id) => this.templates.some((t) => t.value === id));
        this.needsSelection = available.length !== configured.length
          || (data.plan.timers[2].enabled && !data.plan.system_check);
        this.plan = { ...data.plan, templates: available };
        this.revision = data.revision;
        if (this.active) this.poll(seq);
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
  .explain { display:flex; align-items:center; justify-content:space-between;
    gap:16px; padding-bottom:18px; }
  .step {
    display:grid; grid-template-columns:48px 1fr 142px 134px 115px; align-items:center;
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
