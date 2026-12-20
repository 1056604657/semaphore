<template>
  <div class="audit" :class="{ night: $vuetify.theme.dark }">
    <v-toolbar flat>
      <v-app-bar-nav-icon @click="drawer" />
      <v-toolbar-title>{{ tr('title') }}</v-toolbar-title>
      <v-spacer />
      <v-btn icon :title="$t('assets.read')" :disabled="busy" @click="fetchPage(page)">
        <v-icon>mdi-refresh</v-icon>
      </v-btn>
    </v-toolbar>
    <main>
      <p>{{ tr('intro') }}</p>
      <form @submit.prevent="apply">
        <v-text-field dense outlined hide-details clearable v-model="draft.q" maxlength="120"
          prepend-inner-icon="mdi-magnify" :placeholder="tr('query')" />
        <v-text-field dense outlined hide-details v-model="draft.task" type="number"
          min="1" max="2147483647" :label="tr('task')" />
        <v-text-field dense outlined hide-details v-model="draft.start" type="date"
          :label="tr('from')" />
        <v-text-field dense outlined hide-details v-model="draft.end" type="date"
          :label="tr('to')" />
        <v-btn depressed color="primary" type="submit">{{ tr('apply') }}</v-btn>
        <v-btn text @click="reset">{{ tr('clear') }}</v-btn>
      </form>
      <v-chip v-if="instance" small close class="mb-4" @click:close="reset">
        {{ $t('assets.id') }} · {{ instance }}
      </v-chip>
      <v-alert v-if="error" type="error" outlined>{{ tr(error) }}</v-alert>
      <section>
        <div class="tabs">
          <button v-for="k in outcomes" :key="k" :aria-pressed="outcome === k"
            :class="[k, { active: outcome === k }]" @click="select(k)">
            {{ tr(k) }} <strong>{{ count(k) }}</strong>
          </button>
        </div>
        <v-progress-linear v-if="busy" indeterminate />
        <div class="scroll" v-if="items.length">
          <table>
            <thead><tr>
              <th v-for="key in ['target', 'outcome', 'time', 'operator', 'route']"
                :key="key">{{ tr(key) }}</th>
              <th>Playbook</th><th>{{ tr('steps') }}</th><th></th>
            </tr></thead>
            <tbody>
              <tr v-for="h in items" :key="h.task_id + '-' + h.index" @click="open(h)">
                <td>
                  <button class="host" @click.stop="open(h)">{{ h.host || '—' }}</button>
                  <small>{{ h.ip || h.instance || '—' }}</small>
                </td>
                <td>
                  <span :class="['badge', h.outcome]">{{ tr(h.outcome) }}</span>
                  <small v-if="h.check">{{ tr('check') }}</small>
                </td>
                <td>{{ stamp(h.started) }}<small>#{{ h.task_id }}</small></td>
                <td>{{ actor(h) }}</td>
                <td>{{ h.account || '—' }}<small>{{ h.region }}</small></td>
                <td :title="h.playbook">
                  {{ h.script ? h.playbook : h.playbook.split('/').pop() }}
                  <small v-if="h.commit || h.script">
                    {{ (h.commit || h.script).slice(0, 9) }}</small>
                </td>
                <td>{{ h.count }}</td>
                <td><v-icon small>mdi-chevron-right</v-icon></td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else-if="!busy && !error" class="empty">
          <v-icon size="42">mdi-text-box-search-outline</v-icon>
          <h3>{{ tr('empty') }}</h3>
          {{ tr('tip') }}
        </div>
        <footer v-if="count(outcome)">
          {{ tr('count', { n: count(outcome) }) }}
          <v-pagination :value="page" @input="fetchPage" :length="Math.ceil(count(outcome) / 25)"
            :total-visible="5" />
        </footer>
      </section>
    </main>
    <v-dialog :value="!!selected" max-width="730" scrollable @input="close">
      <v-card v-if="selected" class="record" :class="{ night: $vuetify.theme.dark }">
        <v-card-title>
          <div>{{ selected.host || tr('details') }}<small>{{ selected.ip }}</small></div>
          <v-spacer />
          <span :class="['badge', selected.outcome]">{{ tr(selected.outcome) }}</span>
          <v-btn icon :aria-label="$t('assets.close')" @click="close">
            <v-icon>mdi-close</v-icon>
          </v-btn>
        </v-card-title>
        <v-card-text>
          <dl>
            <div v-for="(value, key) in facts" :key="key">
              <dt>{{ key }}</dt><dd>{{ value || '—' }}</dd>
            </div>
          </dl>
          <v-alert v-if="selected.reason" dense text type="warning">
            {{ tr(selected.reason) }}
          </v-alert>
          <h3>{{ tr('steps') }} · {{ selected.count }}</h3>
          <v-progress-linear v-if="loadingDetail" indeterminate />
          <v-alert v-if="detailError" type="error" outlined>{{ tr(detailError) }}</v-alert>
          <div v-for="(step, i) in selected.steps" :key="i" class="step">
            <time>{{ stamp(step.at, true) }}</time>
            <div>
              <b v-if="step.label">{{ tr('step.' + step.label) }}</b>
              <b v-else-if="step.action === 'redacted'">{{ tr('redacted') }}</b>
              <b v-else>{{ step.action }}</b>
              <small v-if="step.label">{{ step.action }}</small>
              <small v-if="step.delegated">{{ tr('delegated') }}</small>
              <small v-if="step.reason && step.reason !== 'redacted'">
                {{ tr(step.reason) }}
              </small>
            </div>
            <span :class="['badge', step.outcome]">{{ tr(step.outcome) }}</span>
          </div>
        </v-card-text>
        <v-card-actions>
          <small>{{ tr('info') }}</small>
          <v-spacer />
          <v-btn text small color="primary" :to="{
            path: '/project/' + projectId + '/history', query: { t: selected.task_id },
          }">{{ tr('taskLink') }}<v-icon right small>mdi-arrow-top-right</v-icon></v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<script>
import axios from 'axios';
import EventBus from '@/event-bus';

export default {
  props: { projectId: Number },
  data() {
    return {
      items: [],
      counts: {},
      draft: {},
      filters: {},
      outcome: 'all',
      page: 1,
      busy: false,
      error: '',
      request: 0,
      selected: null,
      loadingDetail: false,
      detailError: '',
      detailID: 0,
      outcomes: ['all', 'ok', 'changed', 'failed', 'unreachable', 'recovered',
        'skipped', 'incomplete'],
    };
  },
  computed: {
    endpoint() { return `/api/project/${this.projectId}/host-audit`; },
    instance() { return this.$route.query.instance || ''; },
    facts() {
      const h = this.selected;
      return {
        [this.tr('task')]: `#${h.task_id}${h.check ? ` · ${this.tr('check')}` : ''}`,
        [this.tr('operator')]: h.actor && h.user_id
          ? `${h.actor} · #${h.user_id}` : this.actor(h),
        [this.tr('time')]: this.stamp(h.started),
        [this.tr('finish')]: this.stamp(h.finished),
        [this.$t('assets.id')]: h.instance,
        [this.tr('route')]: [h.account, h.region].filter(Boolean).join(' / '),
        ...(h.script ? {
          Bash: h.playbook,
          'SHA-256': h.script,
          [this.$t('batch.code')]: h.exit_code == null ? '—' : String(h.exit_code),
          SSH: 'ansible',
        } : { Playbook: h.playbook, 'Git SHA': h.commit }),
      };
    },
  },
  watch: {
    endpoint: { immediate: true, handler: 'init' },
    instance: 'init',
  },
  methods: {
    drawer() { EventBus.$emit('i-show-drawer'); },
    tr(key, params) { return this.$t(`hostAudit.${key}`, params); },
    actor(h) { return h.actor || (h.user_id ? `#${h.user_id}` : this.tr('system')); },
    stamp(ms, short = false) {
      const d = new Date(ms);
      return short ? d.toTimeString().slice(0, 8)
        : d.toLocaleString(this.$i18n.locale.replace('_', '-'), { hour12: false });
    },
    count(key) {
      if (key !== 'all') return this.counts[key] || 0;
      return Object.values(this.counts).reduce((total, n) => total + n, 0);
    },
    init() {
      this.close();
      this.draft = {};
      this.counts = {};
      this.items = [];
      this.apply();
    },
    reset() {
      if (this.instance) this.$router.replace({ path: this.$route.path });
      else this.init();
    },
    apply() {
      const {
        start, end, q, task,
      } = this.draft;
      if (start && end && start > end) {
        this.error = 'dates';
        return;
      }
      const from = start ? new Date(`${start}T00:00:00`).getTime() : undefined;
      const next = end ? new Date(`${end}T00:00:00`) : null;
      const until = next ? next.setDate(next.getDate() + 1) : undefined;
      this.filters = {
        q, task, from, until, instance: this.instance,
      };
      this.select('all');
    },
    select(key) {
      this.outcome = key;
      this.fetchPage(1);
    },
    async fetchPage(page) {
      this.request += 1;
      const id = this.request;
      this.busy = true;
      this.error = '';
      this.items = [];
      const params = {
        ...this.filters,
        offset: (page - 1) * 25,
        outcome: this.outcome === 'all' ? '' : this.outcome,
      };
      try {
        const { data } = await axios.get(this.endpoint, { params });
        if (this.request !== id) return;
        this.items = data.items;
        this.counts = data.counts;
        this.page = page;
      } catch (err) {
        if (this.request !== id) return;
        this.counts = {};
        this.error = err.response && err.response.status === 403 ? 'denied' : 'error';
      } finally {
        if (this.request === id) this.busy = false;
      }
    },
    close() {
      this.detailID += 1;
      this.selected = null;
    },
    async open(row) {
      this.detailID += 1;
      const id = this.detailID;
      this.selected = row;
      this.loadingDetail = true;
      this.detailError = '';
      try {
        const { data } = await axios.get(`${this.endpoint}/${row.task_id}/${row.index}`);
        if (this.detailID === id) this.selected = data;
      } catch {
        if (this.detailID === id) this.detailError = 'error';
      } finally {
        if (this.detailID === id) this.loadingDetail = false;
      }
    },
  },
};
</script>

<style scoped lang="scss">
.audit, .record {
  --paper: #fff;
  --base: #f4f7fb;
  --ink: #1b2e49;
  --muted: #657690;
  --line: #dfe6ef;
  --accent: #205fc9;
  --hover: #edf4ff;
  &.night {
    --paper:#202833; --base:#181e28; --ink:#e3eaf5; --muted:#adbbcf;
    --line:#394453; --accent:#93bbff; --hover:#263850;
  }
  color:var(--ink); background:var(--paper);
  small { display:block; color:var(--muted); font-size:12px; line-height:1.65; }
  .badge {
    display:inline-flex; align-items:center; font-weight:500; line-height:1.5;
    font-size:12px; color:var(--muted); background:var(--base);
    padding:3px 9px; border-radius:6px; white-space:nowrap;
    &::before {
      content:''; width:6px; height:6px; border-radius:50%; background:currentColor;
      margin-right:6px;
    }
    &.ok { color:#097759; background:#dbf7ec; }
    &.failed { color:#b52841; background:#ffe7eb; }
    &.changed { color:#2256c1; background:#e7efff; }
    &.unreachable { color:#a5530b; background:#fff0d5; }
    &.recovered, &.ignored, &.incomplete { color:#7340b3; background:#f1e9ff; }
  }
}
.audit {
  min-height:100vh; background:var(--base); font-size:14px;
  main { max-width:1600px; margin:auto; padding:24px 3%; }
  p, footer { color:var(--muted); }
  form {
    display:grid; align-items:center; grid-template-columns: minmax(220px,1fr) 120px
      repeat(2,166px) auto auto; gap:10px; margin-bottom:20px;
    .v-input { min-width:0; background:var(--paper); font-size:14px; }
  }
  section { overflow:hidden; background:var(--paper); border:1px solid var(--line);
    border-radius:12px; }
  .tabs { display:flex; overflow:auto; padding:0 12px; border-bottom:1px solid var(--line); }
  .tabs button {
    padding:18px 11px; color:var(--muted); font-size:13px; white-space:nowrap;
    border-bottom:3px solid transparent;
    &:hover { color:var(--accent); }
    &.active { color:var(--accent); border-color:var(--accent); font-weight:600; }
    strong { font-size:12px; background:var(--base); border-radius:6px; padding:3px 6px; }
  }
  .scroll { overflow:auto; }
  table { width:100%; border-collapse:collapse; font-size:13px; text-align:left; }
  td, th { padding:13px 15px; border-bottom:1px solid var(--line); white-space:nowrap;
    max-width:230px; overflow:hidden; text-overflow:ellipsis; }
  th { background:var(--base); font-size:12px; color:var(--muted); font-weight:600; }
  .host { color:var(--accent); font-weight:600; font-size:14px; }
  tbody tr { cursor:pointer; &:hover { background:var(--hover); } }
  footer { display:flex; align-items:center; justify-content:space-between;
    padding:12px 16px; flex-wrap:wrap; }
  .empty { padding:70px 18px; text-align:center; color:var(--muted); h3 { margin:14px 0; } }
  @media(max-width:1250px) {
    form { grid-template-columns:1fr 1fr auto auto; }
    form > :first-child { grid-column:span 3; }
  }
  @media(max-width:720px) {
    main { padding:16px 12px; }
    form { grid-template-columns:repeat(2,minmax(0,1fr)); }
    form > :first-child, form > :nth-child(2) { grid-column:1/-1; }
  }
}
.record {
  .v-card__title { gap:10px; word-break:break-word; }
  .v-card__text { color:var(--ink); }
  .v-card__actions { padding:12px 22px; border-top:1px solid var(--line); }
  dl { display:grid; grid-template-columns:1fr 1fr; gap:10px; background:var(--base);
    padding:15px; border-radius:10px; margin-bottom:18px; }
  dt, time { color:var(--muted); font-size:12px; }
  dd, .step { overflow-wrap:anywhere; }
  .step { display:grid; grid-template-columns:74px minmax(0,1fr) auto; align-items:center;
    border-bottom:1px solid var(--line); padding:13px 0; }
  time { font-family:monospace; }
  @media(max-width:540px) {
    dl { grid-template-columns:1fr; }
    .step { grid-template-columns:1fr auto; gap:4px; }
    time { grid-column:1/-1; }
  }
}
</style>
