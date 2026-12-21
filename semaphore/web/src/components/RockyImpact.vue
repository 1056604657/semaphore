<template>
  <section class="impact">
    <div class="intro">
      <div>
        <h3>{{ t('scope') }}</h3>
        <p>{{ t('help') }}</p>
      </div>
      <RockyDaily v-bind="$attrs" :url="url" :project-id="projectId"
        @completed="completed" />
      <v-btn depressed color="primary" data-testid="rocky-impact"
        :disabled="!feed.updated || feed.running" :loading="busy" @click="check">
        <v-icon small left>mdi-shield-search</v-icon>{{ t('check') }}
      </v-btn>
    </div>
    <v-progress-linear v-if="busy || reading" indeterminate />
    <v-alert text type="error" v-if="failed">{{ t(failed) }}</v-alert>
    <div v-if="!result && !reading" class="start">
      <v-icon size="42" color="primary">mdi-server-security</v-icon>
      <h3>{{ t(feed.running ? 'running' : feed.updated ? 'ready' : 'first') }}</h3>
      <p>{{ t('collect') }}</p>
    </div>
    <template v-else-if="result">
      <div v-if="daily" class="history">
        <div class="caption">
          <b>{{ $t('daily.report') }}</b> · {{ date(result.at) }}
          <span v-if="result.compared"> · {{ $t('daily.since') }} {{ date(result.compared) }}</span>
        </div>
        <v-alert text type="warning" v-if="stale">{{ $t('daily.stale') }}</v-alert>
        <div v-if="result.compared" class="diff">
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
          {{ t(stat.key) }}<strong>{{ stat.value }}</strong>
        </div>
      </div>
      <div class="meta">
        <span v-if="!daily">{{ date(result.at) }} · </span>
        {{ t('coverage', {hosts: result.rows.length,
          sources: result.sources}) }}
        <p>{{ t('impactHint') }}</p>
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
            <td><b>{{ c.count }}</b></td>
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
          {{ item.id }} · {{ t('affected') }} ({{ item.count }})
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
                <td><b>{{ h.hostname }}</b><small>{{ h.ip }}</small></td>
                <td>{{ h.account }} · {{ h.region }}<small>{{ h.os }}</small>
                  <small>{{ date(h.at) }}</small></td>
                <td colspan="2">
                  <div class="evidence" v-for="(p, i) in h.patches" :key="i">
                    <div>{{ p.name }}.{{ p.arch }}
                      <small><a :href="'https://errata.rockylinux.org/api/v2/advisories/' + p.advisory"
                        target="_blank" rel="noopener noreferrer">{{ p.advisory }}</a></small>
                    </div>
                    <div>{{ p.installed }} → <b>{{ p.fixed }}</b></div>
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
import RockyDaily from './RockyDaily.vue';

export default {
  components: { RockyDaily },
  inheritAttrs: false,
  props: {
    projectId: Number, now: Number, url: String, feed: Object, date: Function,
  },
  data() {
    return {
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
  watch: {
    feedVersion: { immediate: true, handler() { this.readLatest(); } },
  },
  computed: {
    feedVersion() { return [this.feed.updated, this.feed.completed, this.feed.running].join('-'); },
    byId() { return new Map(this.result.items.map((item) => [item.id, item])); },
    stale() {
      return this.now - Date.parse(this.result.at) > 86400000
        || this.now - this.result.feed_time > 86400000
        || this.result.feed_time !== this.feed.updated;
    },
    checked() { return this.result.rows.filter((h) => !h.reason).length; },
    exceptions() { return this.result.rows.filter((h) => h.state !== 'checked'); },
    stats() {
      return [
        { key: 'impact', value: this.result.items.length },
        { key: 'affected', value: this.result.affected },
        { key: 'checked', value: this.checked },
        { key: 'excluded', value: this.result.rows.length - this.checked },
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
    completed() {
      this.$emit('refresh');
      this.readLatest();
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
  p, small { color:var(--ops-muted); margin:5px 0 0; }
  table { width:100%; text-align:left; border-collapse:collapse; }
  td, th { padding:12px 18px; border-bottom:1px solid var(--ops-edge); overflow-wrap:anywhere; }
  th { font-size:12px; background:var(--ops-canvas); color:var(--ops-muted); }
}
.impact {
  .intro, .filter, .summary { display:flex; align-items:center; justify-content:space-between;
    gap:16px; padding:18px 22px; }
  .intro > div:first-child { flex:1; }
  .history { padding:0 22px 16px; }
  .diff { display:grid; grid-template-columns:repeat(3, 1fr); gap:16px; }
  .changes { max-height:160px; overflow:auto; font:13px/1.8 monospace; }
  .changes button { color:var(--ops-accent); }
  .summary { background:var(--ops-canvas); margin:0 22px; border-radius:10px; }
  .summary div { flex:1; color:var(--ops-muted); font-size:13px; padding-left:12px; }
  strong { display:block; color:var(--ops-ink); font-size:24px; }
  .meta { padding:16px 22px 4px; color:var(--ops-muted); font-size:13px; }
  details { margin:12px 0; }
  summary { color:var(--ops-accent); cursor:pointer; font-weight:600; }
  .issues { overflow:auto; max-height:200px; line-height:2; }
  .start { padding:46px 20px 60px; background:var(--ops-surface); text-align:center;
    border-top:1px solid var(--ops-edge); }
  .start h3 { margin:12px 0; }
  .filter .v-select { max-width:190px; }
  tbody tr { cursor:pointer; &:hover { background:var(--ops-tint); } }
  td button { color:var(--ops-accent); font-weight:600; white-space:nowrap; }
  .important, .critical { font-weight:600; padding:4px 8px; border-radius:6px; font-size:12px; }
  .important { background:#ffefd5; color:#975012; }
  .critical { background:#ffe6ea; color:#b32540; }
}
.cve-dialog {
  .v-card__text { color:var(--ops-ink); }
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
