<template>
  <section class="impact">
    <div class="workflow">
      <div v-for="(step, i) in steps" :key="step.action"
        :class="['stage', { next: next === i }]">
        <div class="stage-title">
          <span class="number">0{{ i + 1 }}</span>{{ t(step.title) }}
          <v-icon v-if="step.done" small color="success">mdi-check-circle</v-icon>
        </div>
        <div class="status">{{ step.detail }}</div>
        <v-btn depressed color="primary" :outlined="next !== i"
          :data-testid="'rocky-' + step.action" :loading="step.busy"
          :disabled="step.disabled" @click="step.run()">
          <v-icon left small>{{ step.icon }}</v-icon>{{ t(step.label) }}
        </v-btn>
      </div>
    </div>
    <div class="guide" v-if="!reading && !assetLoading">
      <v-icon small color="primary">mdi-information-outline</v-icon>
      <span>{{ t(assetError ? 'assetError' : guidance) }}</span>
      <router-link v-if="assetError || next === 1 || assets.missing"
        :to="'/project/' + projectId + '/assets'">{{ $t('assets.title') }} ↗</router-link>
    </div>
    <v-progress-linear v-if="busy || reading" indeterminate />
    <v-alert text type="error" v-if="failed">{{ t(failed) }}</v-alert>
    <div v-if="!result && !reading && !failed" class="start">
      <v-icon size="36" color="primary">mdi-shield-search</v-icon>
      <h3>{{ t(busy ? 'comparing' : 'emptyReport') }}</h3>
      <p>{{ t('onlyLocal') }}</p>
    </div>
    <template v-if="result">
      <div class="report-heading">
        <h3>{{ t('results') }}</h3>
        <span>{{ daily ? $t('daily.report') : t('manualReport') }} · {{ date(result.at) }}</span>
        <span>{{ t('coverage', {hosts: result.rows.length, sources: result.sources}) }}</span>
      </div>
      <v-alert text type="warning" class="mx-5" v-if="stale">{{ t('outdated') }}</v-alert>
      <div v-if="daily && result.compared" class="history">
        <div class="caption">{{ $t('daily.since') }} · {{ date(result.compared) }}</div>
        <div class="diff">
          <details v-for="k in ['added', 'resolved', 'unknown']" :key="k">
            <summary>{{ $t('daily.' + k) }} · {{ (result[k] || []).length }}</summary>
            <div class="changes">
              <div v-for="c in result[k]" :key="c">
                <button v-if="k === 'added'" @click="open(byId.get(c))">{{ c }}</button>
                <span v-else>{{ c }}</span>
              </div>
            </div>
          </details>
        </div>
      </div>
      <div class="summary">
        <div v-for="stat in stats" :key="stat.key">
          <span class="stat-icon" :class="stat.key"><v-icon>{{ stat.icon }}</v-icon></span>
          <div>{{ t(stat.key) }}<strong>{{ stat.value }}</strong></div>
        </div>
      </div>
      <div class="meta">
        <p v-if="result.items.length">{{ t('openCve') }}</p>
        <v-alert text type="warning" v-if="!checked">{{ t(result.rows.length
          ? 'collect' : 'noHosts') }}</v-alert>
        <details v-if="exceptions.length || result.missing.length || result.skipped">
          <summary>{{ t('exceptions', {n: exceptions.length, m: result.missing.length,
            s: result.skipped}) }}</summary>
          <p v-if="result.missing.length">{{ t('missing') }} · {{ result.missing.join(', ') }}</p>
          <p v-if="result.skipped">{{ t('noFix') }} · {{ result.skipped }}</p>
          <div class="issues">
            <div v-for="(h, i) in exceptions" :key="i">
              <b>{{ h.hostname }}</b> · {{ h.ip }} · {{ h.account }} ·
              {{ t(h.reason || (h.state === 'reboot' ? 'reboot' : 'ambiguous')) }}
            </div>
          </div>
        </details>
      </div>
      <div class="filter" v-if="result.items.length">
        <v-text-field outlined dense clearable hide-details prepend-inner-icon="mdi-magnify"
          v-model="query" :placeholder="t('search')" @input="page = 1" />
        <v-select outlined dense hide-details v-model="severity" @change="page = 1"
          :items="['allCVE','critical','important'].map(k => ({text:t(k),value:k}))" />
      </div>
      <table v-if="filtered.length">
        <thead><tr>
          <th>CVE</th><th>{{ t('severity') }}</th><th>{{ t('affected') }}</th>
          <th>{{ t('fixes') }}</th><th>{{ t('latest') }}</th><th></th>
        </tr></thead>
        <tbody>
          <tr v-for="c in visible" :key="c.id" @click="open(c)">
            <td><button @click.stop="open(c)">{{ c.id }}</button></td>
            <td><span :class="c.severity">{{ t(c.severity) }}</span></td>
            <td><v-icon small class="mr-2">mdi-server</v-icon><b>{{ c.count }}</b></td>
            <td>{{ c.names.slice(0, 2).join(', ') }}
              <small v-if="c.names.length > 2"> +{{ c.names.length - 2 }}</small></td>
            <td>{{ date(c.published, true) }}</td>
            <td><v-icon small>mdi-chevron-right</v-icon></td>
          </tr>
        </tbody>
      </table>
      <p v-else-if="checked" class="pa-5">{{ t(result.items.length ? 'none' : 'noBelow') }}</p>
      <v-pagination v-if="filtered.length > 20" v-model="page" class="py-3"
        :length="Math.ceil(filtered.length / 20)" :total-visible="6" />
    </template>
    <v-dialog :value="!!item" max-width="1100" scrollable @input="item = null">
      <v-card v-if="item" class="cve-dialog">
        <v-card-title>
          <span class="mr-3">{{ item.id }}</span>
          <span :class="item.severity">{{ t(item.severity) }}</span>
          <span class="ml-4 subtitle-2">{{ t('affected') }} · {{ item.count }}</span>
          <v-spacer />
          <v-btn icon :title="$t('assets.close')" @click="item = null">
            <v-icon>mdi-close</v-icon>
          </v-btn>
        </v-card-title>
        <v-card-text>
          <p>{{ t('impactHint') }}</p>
          <v-text-field outlined dense clearable hide-details prepend-inner-icon="mdi-magnify"
            v-model="hostQuery" :placeholder="t('find')" @input="hostPage = 1" />
          <table class="mt-4">
            <thead><tr>
              <th>{{ $t('assets.host') }}</th>
              <th>{{ $t('assets.account') }}</th><th>{{ t('fixes') }}</th>
              <th>{{ t('installed') }} → {{ t('fixedVersion') }}</th>
            </tr></thead>
            <tbody>
              <tr v-for="h in shown" :key="h.id + h.account + h.region">
                <td><b>{{ h.hostname }}</b><small class="address">{{ h.ip }}</small></td>
                <td>{{ h.account }} · {{ h.region }}<small>{{ h.os }}</small>
                  <small>{{ date(h.at) }}</small></td>
                <td colspan="2">
                  <div class="evidence" v-for="(p, i) in h.patches" :key="i">
                    <div>{{ p.name }}.{{ p.arch }}
                      <small><a :href="'https://errata.rockylinux.org/api/v2/advisories/' + p.advisory"
                        target="_blank" rel="noopener noreferrer">{{ p.advisory }}</a></small>
                    </div>
                    <div class="version">{{ p.installed }} <v-icon small>mdi-arrow-right</v-icon>
                      <b>{{ p.fixed }}</b></div>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-if="!shown.length">{{ t('noMatches') }}</p>
        </v-card-text>
        <v-pagination v-if="hosts.length > 10" v-model="hostPage" class="py-3"
          :length="Math.ceil(hosts.length / 10)" :total-visible="6" />
      </v-card>
    </v-dialog>
  </section>
</template>

<script>
import axios from 'axios';
import { hostsForCVE, summarizeImpact } from '@/lib/rockyImpact';

export default {

  inheritAttrs: false,
  props: {
    loading: Boolean,
    syncing: Boolean,
    projectId: Number,
    now: Number,
    url: String,
    feed: Object,
    date: Function,
  },
  data() {
    return {
      assets: {},
      assetLoading: false,
      assetSync: false,
      assetError: false,
      result: null,
      request: 0,
      daily: false,
      reading: false,
      busy: false,
      failed: '',
      query: '',
      severity: 'allCVE',
      page: 1,
      item: null,
      hostQuery: '',
      hostPage: 1,
    };
  },
  mounted() {
    this.readAssets();
    window.addEventListener('focus', this.readAssets);
  },
  beforeDestroy() {
    this.disposed = true;
    window.removeEventListener('focus', this.readAssets);
    clearTimeout(this.timer);
  },
  watch: {
    feedVersion: { immediate: true, handler() { this.readLatest(); } },
  },
  computed: {
    feedReady() {
      return !!this.feed.updated && !this.feed.failed && this.feed.total > 0
        && this.feed.next >= this.feed.pages && this.now - this.feed.updated <= 86400000;
    },
    next() {
      if (!this.feedReady) return 0;
      if (!this.assets.hosts || this.assets.missing) return 1;
      return this.assets.fresh ? 3 : 2;
    },
    guidance() {
      if (this.feed.running) return 'running';
      if (this.next === 1 && this.assets.missing) return 'missingAssets';
      if (this.next === 3 && this.assets.fresh < this.assets.hosts) return 'partialPackages';
      if (this.next === 3 && this.result && !this.stale) return 'onlyLocal';
      return ['feedGuide', 'assetGuide', 'rpmGuide', 'ready'][this.next];
    },
    steps() {
      const a = this.assets;
      return [
        {
          title: 'advisories',
          action: 'sync',
          icon: 'mdi-sync',
          label: this.feed.failed ? 'resume' : 'sync',
          done: this.feedReady,
          detail: this.feed.updated ? this.date(this.feed.updated) : this.t('never'),
          busy: this.syncing || this.feed.running,
          disabled: this.loading || this.feed.running,
          run: () => this.$emit('sync'),
        },
        {
          title: 'fleet',
          action: 'assets',
          icon: 'mdi-cloud-sync-outline',
          label: 'syncAssets',
          done: !!a.hosts && !a.missing,
          detail: this.assetError ? '—' : this.t('fleetCount', { n: a.hosts || 0, m: a.sources || 0 }),
          busy: this.assetSync,
          disabled: this.assetLoading,
          run: () => this.readAssets(true),
        },
        {
          title: 'packageData',
          action: 'inspection',
          icon: 'mdi-play-outline',
          label: 'capture',
          done: !!a.hosts && a.fresh === a.hosts,
          detail: this.assetError ? '—' : this.t('rpmCount', { n: a.fresh || 0, m: a.hosts || 0 }),
          disabled: this.assetSync,
          run: () => this.$emit('prepare'),
        },
        {
          title: 'compare',
          action: 'impact',
          icon: 'mdi-shield-search',
          label: 'check',
          done: !!this.result && !!this.checked && !this.stale,
          detail: this.result ? this.date(this.result.at) : this.t('notChecked'),
          busy: this.busy,
          disabled: !this.feed.updated || this.feed.running || this.assetSync,
          run: () => this.check(),
        },
      ];
    },
    feedVersion() { return [this.feed.updated, this.feed.completed, this.feed.running].join('-'); },
    byId() { return new Map(this.result.items.map((item) => [item.id, item])); },
    stale() {
      return Date.parse(this.assets.latest) > Date.parse(this.result.at)
        || this.now - Date.parse(this.result.at) > 86400000
        || this.now - this.result.feed_time > 86400000
        || this.result.feed_time !== this.feed.updated;
    },
    checked() { return this.result.rows.filter((h) => !h.reason).length; },
    exceptions() { return this.result.rows.filter((h) => h.state !== 'checked'); },
    stats() {
      return [
        { key: 'impact', icon: 'mdi-shield-alert-outline', value: this.result.items.length },
        { key: 'affected', icon: 'mdi-server', value: this.result.affected },
        { key: 'checked', icon: 'mdi-check-circle-outline', value: this.checked },
        { key: 'excluded', icon: 'mdi-help-circle-outline', value: this.result.rows.length - this.checked },
      ];
    },
    filtered() {
      const q = (this.query || '').toLowerCase().trim();
      return this.result.items.filter((c) => (this.severity === 'allCVE'
        || this.severity === c.severity) && c.search.includes(q));
    },
    visible() { return this.filtered.slice((this.page - 1) * 20, this.page * 20); },
    selection() { return this.item ? hostsForCVE(this.result, this.item) : []; },
    hosts() {
      const q = (this.hostQuery || '').toLowerCase().trim();
      return this.selection.filter((h) => [h.hostname, h.ip, h.account].join(' ')
        .toLowerCase().includes(q));
    },
    shown() { return this.hosts.slice((this.hostPage - 1) * 10, this.hostPage * 10); },
  },
  methods: {
    t(key, args) { return this.$t(`rocky.${key}`, args); },
    async readAssets(sync = false) {
      if (this.assetLoading) return;
      this.assetLoading = true;
      this.assetSync = sync === true;
      clearTimeout(this.timer);
      try {
        const { data } = await axios({
          url: `/api/project/${this.projectId}/cloud-assets`,
          params: { summary: 1 },
          method: this.assetSync ? 'post' : 'get',
        });
        this.assets = data;
        this.assetError = false;
      } catch {
        this.assetError = true;
        this.assets = {};
      } finally {
        this.assetLoading = false;
        this.assetSync = false;
        if (!this.disposed) this.timer = setTimeout(() => this.readAssets(), 300000);
      }
    },
    async readLatest() {
      this.request += 1;
      const seq = this.request;
      this.reading = true;
      this.failed = '';
      try {
        const { data } = await axios.get(`${this.url}/daily`, { params: { report: 1 } });
        if (seq !== this.request) return;
        this.item = null;
        this.query = '';
        this.page = 1;
        this.severity = 'allCVE';
        this.daily = !!data.report;
        this.result = data.report ? summarizeImpact(data.report) : null;
      } catch {
        if (seq === this.request) this.failed = 'error';
      } finally {
        if (seq === this.request) this.reading = false;
      }
    },
    async check() {
      this.request += 1;
      const seq = this.request;
      this.failed = '';
      this.reading = false;
      this.daily = false;
      this.busy = true;
      this.result = null;
      try {
        const { data } = await axios.post(`${this.url}/impact`, {
          confirm: true, updated: this.feed.updated, completed: this.feed.completed,
        });
        if (seq !== this.request) return;
        this.query = '';
        this.severity = 'allCVE';
        this.page = 1;
        this.result = summarizeImpact(data);
        this.readAssets();
      } catch (e) {
        if (seq !== this.request) return;
        const conflict = e.response && e.response.status === 409;
        this.failed = conflict ? 'conflict' : 'error';
        if (conflict) this.$emit('refresh');
      } finally {
        this.busy = false;
      }
    },
    open(item) {
      this.item = item;
      this.hostQuery = '';
      this.hostPage = 1;
    },
  },
};
</script>

<style scoped lang="scss">
.impact, .cve-dialog {
  color:var(--ops-ink); font-size:14px;
  .important, .critical { font-weight:600; padding:4px 8px; border-radius:6px; font-size:12px; }
  .important { background:#ffefd5; color:#975012; }
  .critical { background:#ffe6ea; color:#b32540; }
  p, small { color:var(--ops-muted); margin:5px 0 0; }
  table { width:100%; text-align:left; border-collapse:collapse; }
  td, th { padding:12px 18px; border-bottom:1px solid var(--ops-edge); overflow-wrap:anywhere; }
  th { font-size:12px; background:var(--ops-canvas); color:var(--ops-muted); }
}
.impact {
  .workflow { display:grid; grid-template-columns:repeat(4, minmax(0, 1fr)); }
  .stage { display:flex; flex-direction:column; align-items:flex-start; padding:20px;
    box-shadow:inset 0 3px transparent; }
  .stage + .stage { border-left:1px solid var(--ops-edge); }
  .stage-title { display:flex; align-items:center; gap:9px; font-size:15px; font-weight:600; }
  .number { background:var(--ops-canvas); color:var(--ops-muted); border-radius:7px;
    padding:4px 7px; font-size:12px; font-variant-numeric:tabular-nums; }
  .next { box-shadow:inset 0 3px var(--ops-accent);
    .number { background:var(--ops-tint); color:var(--ops-accent); }
  }
  .status { font-size:13px; color:var(--ops-muted); margin:9px 0 15px; flex:1; }
  .guide, .report-heading { display:flex; gap:10px; align-items:center;
    padding:12px 20px; font-size:13px; }
  .guide { background:var(--ops-tint); }
  .guide a { margin-left:auto; white-space:nowrap; }
  .report-heading { color:var(--ops-muted); gap:18px; padding:20px; }
  .report-heading h3 { font-size:17px; color:var(--ops-ink); margin-right:auto; }
  .filter { display:flex; align-items:center; gap:16px; padding:16px 22px; }
  .filter .v-input { font-size:14px; }
  .history { padding:0 22px 16px; }
  .diff { display:grid; grid-template-columns:repeat(3, 1fr); gap:16px; }
  .changes { max-height:160px; overflow:auto; font:13px/1.8 monospace; }
  .changes button { color:var(--ops-accent); }
  .summary { display:grid; grid-template-columns:repeat(4, minmax(0, 1fr)); margin:0 20px;
    border-radius:10px; border:1px solid var(--ops-edge); }
  .summary > div { display:flex; align-items:center; gap:14px; color:var(--ops-muted);
    font-size:13px; padding:14px 18px; }
  .summary > div + div { border-left:1px solid var(--ops-edge); }
  .stat-icon { display:grid; place-items:center; width:42px; height:42px; border-radius:12px;
    background:var(--ops-tint); color:var(--ops-accent);
    .v-icon { color:inherit; }
    &.impact { color:#b32540; background:#ffe9ed; }
    &.checked { color:#067155; background:#d8f6ec; }
    &.excluded { color:#975012; background:#ffefd5; }
  }
  strong { display:block; font-size:24px; color:var(--ops-ink); }
  .meta { padding:16px 22px 4px; color:var(--ops-muted); font-size:13px; }
  details { margin:10px 0; }
  .meta details { background:var(--ops-canvas); padding:12px 15px; border-radius:8px; }
  .meta summary { color:var(--ops-ink); }
  .meta { padding-bottom:12px; }
  @media(max-width:1250px) {
    .stage, .summary > div { padding:14px 10px; }
    .stage-title { font-size:14px; gap:6px; }
    .stage .v-btn { padding:0 9px; font-size:12px; }
  }
  summary { color:var(--ops-accent); cursor:pointer; font-weight:600; }
  .issues { overflow:auto; max-height:200px; line-height:2; }
  .start { padding:46px 20px 60px; background:var(--ops-surface); text-align:center;
    border-top:1px solid var(--ops-edge); }
  .start h3 { margin:12px 0; }
  .filter .v-select { max-width:190px; }
  tbody tr { cursor:pointer; &:hover { background:var(--ops-tint); } }
  td button { color:var(--ops-accent); font-weight:600; white-space:nowrap; }

}
.cve-dialog {
  .v-card__text { color:var(--ops-ink); }
  .v-card__title { padding-bottom:18px; border-bottom:1px solid var(--ops-edge); }
  .address, .version { font:13px/1.6 ui-monospace, monospace; }
  .version b { color:var(--ops-accent); }
  p { margin:0 0 14px; }
  small { display:block; font-size:13px; }
  table { table-layout:fixed; }
  td, th { padding:10px; }
  th:nth-child(1), th:nth-child(2) { width:19%; }
  th:nth-child(3) { width:21%; }
  .evidence { display:grid; grid-template-columns:1fr 2fr; gap:14px; padding:6px 0; }
  .evidence + .evidence { border-top:1px solid var(--ops-edge); }
}
</style>
