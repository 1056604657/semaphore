<template>
  <div class="ops-page rocky">
    <OpsPageHeader icon="mdi-shield-check-outline" :title="t('title')">
      <v-btn icon :aria-label="$t('assets.read')" :title="$t('assets.read')"
        :disabled="busy" @click="refresh">
        <v-icon>mdi-refresh</v-icon>
      </v-btn>
    </OpsPageHeader>
    <main>
      <header>
        <div>
          <h2>{{ t('heading') }}</h2>
          <p>{{ t('intro') }}</p>
        </div>
        <div class="actions">
          <RockyDaily v-if="manager" :is-admin="isAdmin" :user-permissions="userPermissions"
            :url="url" :project-id="projectId" :key="projectId" @completed="completed" />
          <v-btn depressed color="primary" v-if="manager && !impact"
            :loading="syncing || feed.running"
            :disabled="busy || feed.running"
            data-testid="rocky-sync" @click="load(1, true)">
            <v-icon left small>mdi-sync</v-icon>{{ t(feed.failed ? 'resume' : 'sync') }}
          </v-btn>
        </div>
      </header>
      <div class="source" v-if="!manager || !impact || feed.running">
        <v-icon small>mdi-cloud-check-outline</v-icon>
        {{ feed.updated ? t('last') + ' · ' + date(feed.updated) : t('never') }}
        <span v-if="feed.total">{{ t('upstream', {n: feed.total}) }}</span>
        <span v-if="feed.pages">{{ t('backfill', {done: feed.next, total: feed.pages}) }}</span>
        <b v-if="feed.running">{{ t('running') }}</b>
      </div>
      <v-progress-linear class="mb-3" v-if="feed.running" :indeterminate="!feed.pages"
        :value="feed.pages ? 100 * feed.next / feed.pages : 0" />
      <v-alert v-if="error || feed.failed || stale || incomplete" text type="warning">
        {{ t(error || warning) }}
        <span v-if="feed.failed && feed.error">{{ t('problem.' + feed.error) }}
          {{ feed.http_status || '' }}</span>
        <span v-if="feed.failed && feed.running">{{ t('retry') }}</span>
      </v-alert>
      <div class="tabs mb-3" v-if="manager">
        <button :class="{active: impact}" @click="impact = true">{{ t('impact') }}</button>
        <button :class="{active: !impact}" data-testid="rocky-catalog"
          @click="impact = false">{{ t('catalog') }}</button>
      </div>
      <RockyImpact ref="review" :syncing="syncing" :loading="busy"
        @prepare="prepare" @sync="load(1, true)"
        @refresh="load(1)" v-if="manager" v-show="impact" :url="url"
        :feed="feed" :date="date" :project-id="projectId" :now="now"
        :key="projectId" />
      <section v-show="!impact || !manager">
        <div class="tools">
          <v-text-field outlined dense clearable hide-details prepend-inner-icon="mdi-magnify"
            :placeholder="t('search')" v-model="query" maxlength="120" @input="search" />
          <v-select outlined dense hide-details clearable :label="t('version')"
            :items="[8, 9, 10]" v-model="major" @change="load(1)" />
        </div>
        <div class="tabs">
          <button v-for="kind in ['all', 'critical', 'important']" :key="kind"
            :class="{active: severity === kind}" @click="severity = kind; load(1)">
            {{ t(kind) }} <b>{{ total(kind) }}</b>
          </button>
        </div>
        <v-progress-linear v-if="busy" indeterminate />
        <div class="scroll" v-if="items.length">
          <table>
            <thead><tr>
              <th>{{ t('severity') }}</th><th>{{ t('notice') }}</th><th>Rocky Linux</th>
              <th>CVE</th><th>{{ t('release') }}</th><th></th>
            </tr></thead>
            <tbody>
              <tr v-for="a in items" :key="a.id + '-' + a.major" @click="open(a)">
                <td><span :class="['badge',a.severity]">{{ t(a.severity) }}</span></td>
                <td><button @click.stop="open(a)">{{ a.id }}</button>
                  <small>{{ a.title }}</small></td>
                <td><span class="os">Rocky {{ a.major }}</span></td>
                <td class="mono">{{ firstCVE(a) }}
                  <b v-if="a.cves.length > 1">+{{ a.cves.length - 1 }}</b>
                </td>
                <td>{{ date(a.published, true) }}</td>
                <td><v-icon small>mdi-chevron-right</v-icon></td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else-if="!busy" class="empty">
          <v-icon size="40">mdi-shield-search</v-icon>
          <p>{{ t(feed.updated ? 'none' : 'first') }}</p>
          <p v-if="!manager">{{ t('permissions') }}</p>
        </div>
        <v-pagination v-if="total(severity) > 20" :value="page" class="py-3"
          :length="Math.ceil(total(severity) / 20)" :total-visible="6" @input="load($event)" />
      </section>
    </main>
    <v-dialog v-model="prepareDialog" max-width="540">
      <v-card>
        <v-card-title>{{ t('capture') }}</v-card-title>
        <v-card-text>
          <v-progress-linear v-if="preparing" indeterminate />
          <p v-else-if="prepareError">{{ t('error') }}</p>
          <template v-else-if="templates.length">
            <v-select v-model="template" :items="templates" return-object dense outlined
              item-text="name" item-value="id" :label="t('selectTemplate')" />
            <p v-if="template"><code>{{ template.playbook }}</code></p>
            {{ t('manual') }}
          </template>
          <p v-else>
            {{ t('noTemplate') }}
            <router-link :to="'/project/' + projectId + '/templates'">
              {{ $t('taskTemplates') }}
            </router-link>
          </p>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn text @click="prepareDialog = false">{{ $t('assets.close') }}</v-btn>
          <v-btn color="primary" :disabled="!template" depressed
            @click="prepareDialog = false; taskDialog = true">{{ t('choose') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <NewTaskDialog v-model="taskDialog" :template="template"
      :project-id="projectId" :can-read="true" :key="projectId" />
    <v-dialog :value="!!item" @input="close" scrollable :max-width="report ? 1120 : 800">
      <v-card class="review" v-if="item">
        <v-card-title>
          <span :class="['badge',item.severity]">{{ t(item.severity) }}</span>
          <strong>{{ item.id }}</strong><span class="os">Rocky {{ item.major }}</span>
          <v-spacer />
          <v-btn icon :title="$t('assets.close')" @click="close"><v-icon>mdi-close</v-icon></v-btn>
        </v-card-title>
        <v-card-text>
          <v-progress-linear v-if="loading" indeterminate />
          <v-alert v-if="problem" text type="error">{{ t(problem) }}</v-alert>
          <template v-if="!report">
            <h3>{{ item.title }}</h3>
            <a :href="'https://errata.rockylinux.org/api/v2/advisories/' + item.id"
              target="_blank" rel="noopener noreferrer">
              {{ t('link') }} ↗
            </a> · {{ date(item.published, true) }}
            <div class="cves">
              <span v-for="id in item.cves" :key="id">{{ id }}</span>
              <small v-if="!item.cves.length">{{ t('noCVE') }}</small>
            </div>
            <v-alert v-if="item.incomplete" type="warning" text>{{ t('noFix') }}</v-alert>
            <p v-if="item.reboot">{{ t('rebootHint') }}</p>
            <p v-if="item.restart">{{ t('restartHint') }}</p>
            <h3>{{ t('fixes') }} · {{ item.count }}</h3>
            <div class="scroll fixes">
              <table><tbody>
                <tr v-for="(fix, i) in item.fixes" :key="i">
                  <td>{{ fix.name }}</td><td>{{ fix.arch }}</td>
                  <td class="mono">{{ fix.version }}</td>
                </tr>
              </tbody></table>
            </div>
            <div class="hint">
              <b>{{ t('scope') }}</b>
              <div>{{ t('help') }}</div>
              <div>{{ t('collect') }}</div>
              <router-link :to="'/project/' + projectId + '/assets'">
                {{ $t('assets.title') }}
              </router-link> ·
              <router-link :to="'/project/' + projectId + '/templates'">
                {{ $t('taskTemplates') }}
              </router-link>
            </div>
            <p v-if="!manager">{{ t('permissions') }}</p>
          </template>
          <template v-else>
            <div class="line">
              <h3>{{ t('report') }}</h3>
              <span>{{ t('coverage',{hosts: report.rows.length, sources:report.sources}) }}</span>
              <small>{{ date(report.at) }}</small>
            </div>
            <p>{{ t('baseline') }}</p>
            <v-alert v-if="report.missing.length" type="warning" text>
              {{ t('missing') }} · {{ report.missing.join(', ') }}
            </v-alert>
            <div class="empty" v-if="!report.rows.length">{{ t('noHosts') }}</div>
            <template v-else>
              <v-text-field outlined dense clearable hide-details v-model="hostQuery"
                @input="resultPage = 1" :placeholder="t('find')" prepend-inner-icon="mdi-magnify" />
              <div class="tabs">
                <button v-for="k in groups" :key="k" :class="{active: group === k}"
                  @click="group = k; resultPage = 1">
                  {{ t(k) }} <b>{{ subset(k).length }}</b>
                </button>
              </div>
              <div class="scroll" v-if="filtered.length">
                <table>
                  <thead><tr>
                    <th>{{ $t('assets.host') }}</th><th>{{ $t('assets.account') }}</th>
                    <th>{{ t('state') }}</th><th>{{ t('at') }}</th>
                  </tr></thead>
                  <tbody v-for="(h,i) in visible" :key="i">
                    <tr>
                      <td><strong>{{ h.hostname || h.id }}</strong>
                        <small class="mono">{{ h.ip }}</small></td>
                      <td>{{ h.account }}<small>{{ h.region }} · {{ h.os }}</small></td>
                      <td><span :class="['badge',h.state]">{{ t(h.state) }}</span>
                        <small v-if="h.reason">{{ t(h.reason) }}</small></td>
                      <td>{{ date(h.at) }}<small v-if="h.task">#{{ h.task }}</small></td>
                    </tr>
                    <tr v-if="h.evidence.length">
                      <td colspan="4" class="evidence">
                        <details :key="h.id + h.hostname" :open="h.state === 'below'
                          || h.state === 'reboot'">
                          <summary>{{ t('more') }} · {{ h.evidence.length }}</summary>
                          <p v-if="h.kernel">{{ $t('assets.kernel') }} · {{ h.kernel }}</p>
                          <div v-for="(e,j) in h.evidence" :key="j" class="pkg">
                            <b>{{ e.name }}.{{ e.arch }}</b>
                            <span>{{ t('installed') }} · {{ e.installed }}</span>
                            <span>{{ t('fixedVersion') }} · {{ e.fixed || '—' }}</span>
                            <span>{{ t(e.state) }}</span>
                          </div>
                        </details>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <div v-else class="empty">{{ t('noMatches') }}</div>
              <v-pagination v-if="filtered.length > 10" v-model="resultPage"
                :length="Math.ceil(filtered.length / 10)" :total-visible="5" />
            </template>
          </template>
        </v-card-text>
        <v-card-actions>
          <v-btn text v-if="report" @click="report = null">{{ t('back') }}</v-btn>
          <v-btn text v-if="report" @click="download">{{ t('export') }}</v-btn>
          <v-spacer />
          <v-btn v-if="manager" color="primary" depressed :loading="loading"
            :disabled="!ready || !!problem" @click="review" data-testid="review">
            <v-icon small left>mdi-clipboard-search-outline</v-icon>
            {{ t(report ? 'again' : 'confirm') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<script>
import OpsPageHeader from '@/components/OpsPageHeader.vue';
import RockyDaily from '@/components/RockyDaily.vue';
import RockyImpact from '@/components/RockyImpact.vue';
import axios from 'axios';
import isSystemCheck from '@/lib/systemCheck';
import NewTaskDialog from '@/components/NewTaskDialog.vue';
import PermissionsCheck from '@/components/PermissionsCheck';
import { USER_PERMISSIONS } from '@/lib/constants';

export default {
  mixins: [PermissionsCheck],
  components: {
    RockyDaily, RockyImpact, OpsPageHeader, NewTaskDialog,
  },
  props: { projectId: Number },
  data() {
    return {
      impact: true,
      poller: null,
      now: Date.now(),
      templates: [],
      template: null,
      prepareError: false,
      prepareDialog: false,
      preparing: false,
      taskDialog: false,
      request: 0,
      detail: 0,
      item: null,
      report: null,
      feed: {},
      counts: {},
      items: [],
      query: '',
      major: null,
      severity: 'all',
      page: 1,
      busy: false,
      syncing: false,
      loading: false,
      ready: false,
      error: '',
      problem: '',
      timer: null,
      group: 'below',
      hostQuery: '',
      resultPage: 1,
      groups: ['below', 'reboot', 'review', 'fixed', 'na', 'any'],
    };
  },
  computed: {
    manager() { return this.can(USER_PERMISSIONS.manageProjectResources); },
    url() { return `/api/project/${this.projectId}/rocky`; },
    path() { return `${this.url}/${this.item.id}/${this.item.major}`; },
    incomplete() {
      return !this.feed.running && this.feed.updated
        && (!this.feed.total || this.feed.next < this.feed.pages);
    },
    warning() {
      if (this.feed.failed) return 'failed';
      return this.incomplete ? 'incomplete' : 'staleFeed';
    },
    stale() {
      return this.feed.updated && (this.now - this.feed.updated > 86400000
      || this.feed.updated > this.now + 60000);
    },
    filtered() { return this.subset(this.group); },
    visible() { return this.filtered.slice((this.resultPage - 1) * 10, this.resultPage * 10); },
  },
  watch: {
    projectId: {
      immediate: true,
      handler() {
        this.close();
        this.taskDialog = false;
        this.prepareDialog = false;
        this.template = null;
        this.templates = [];
        this.impact = true;
        this.feed = {};
        this.query = '';
        this.major = null;
        this.severity = 'all';
        this.items = [];
        this.counts = {};
        this.load(1);
      },
    },
  },
  mounted() { this.clock = setInterval(() => { this.now = Date.now(); }, 60000); },
  beforeDestroy() {
    this.request += 1;
    clearInterval(this.clock);
    clearTimeout(this.timer);
    clearTimeout(this.poller);
  },
  methods: {
    t(key, args) { return this.$t(`rocky.${key}`, args); },
    date(value, short) {
      if (!value) return '—';
      const d = new Date(value);
      const locale = this.$i18n.locale.replace('_', '-');
      return short ? d.toLocaleDateString(locale) : d.toLocaleString(locale);
    },
    firstCVE(a) {
      const q = (this.query || '').toLowerCase();
      return a.cves.find((v) => v.toLowerCase().includes(q)) || a.cves[0] || '—';
    },
    total(k) {
      if (k !== 'all') return this.counts[k] || 0;
      return Object.values(this.counts).reduce((s, n) => s + n, 0);
    },
    refresh() {
      this.load(this.page);
      if (this.$refs.review) this.$refs.review.readAssets();
    },
    completed() {
      this.refresh();
      if (this.$refs.review) this.$refs.review.readLatest();
    },
    async prepare() {
      const pid = this.projectId;
      this.template = null;
      this.prepareDialog = true;
      this.preparing = true;
      this.prepareError = false;
      try {
        const [{ data: inventories }, { data: templates }] = await Promise.all([
          axios.get(`/api/project/${pid}/inventory?app=ansible`),
          axios.get(`/api/project/${pid}/templates?app=ansible`),
        ]);
        if (pid !== this.projectId) return;
        const live = (inventories || []).filter((i) => i.type === 'bcc'
          && !i.runner_tag && !JSON.parse(i.inventory).demo).map((i) => i.id);
        this.templates = (templates || []).filter((tpl) => live.includes(tpl.inventory_id)
          && this.can(USER_PERMISSIONS.runProjectTasks, tpl)
          && isSystemCheck(tpl));
        if (this.templates.length === 1) [this.template] = this.templates;
      } catch {
        if (pid === this.projectId) this.prepareError = true;
      } finally {
        if (pid === this.projectId) this.preparing = false;
      }
    },
    search() {
      clearTimeout(this.timer);
      this.timer = setTimeout(() => this.load(1), 320);
    },
    poll(id) {
      clearTimeout(this.poller);
      if (!this.feed.running) return;
      this.poller = setTimeout(async () => {
        try {
          const { data } = await axios.get(this.url, { params: { status: 1 } });
          if (id !== this.request) return;
          this.feed = data;
          this.error = '';
          if (!data.running) {
            this.load(1);
            return;
          }
        } catch {
          if (id !== this.request) return;
          this.error = 'error';
        }
        this.poll(id);
      }, 3000);
    },
    async load(page, sync = false) {
      clearTimeout(this.poller);
      clearTimeout(this.timer);
      this.request += 1;
      const id = this.request;
      this.busy = true;
      this.error = '';
      this.syncing = sync;
      const params = {
        q: this.query,
        major: this.major,
        offset: (page - 1) * 20,
        severity: this.severity === 'all' ? '' : this.severity,
      };
      try {
        const { data } = await axios({ url: this.url, method: sync ? 'post' : 'get', params });
        if (id !== this.request) return;
        this.feed = data.feed;
        this.items = data.items;
        this.counts = data.counts;
        this.page = page;
      } catch {
        if (id === this.request) this.error = sync ? 'failed' : 'error';
      } finally {
        if (id === this.request) {
          this.busy = false;
          this.syncing = false;
          this.poll(id);
        }
      }
    },
    close() {
      this.detail += 1;
      this.item = null;
      this.report = null;
      this.ready = false;
      this.problem = '';
    },
    async open(row) {
      this.close();
      const id = this.detail;
      this.item = row;
      this.loading = true;
      try {
        const { data } = await axios.get(this.path);
        if (id === this.detail) {
          this.item = data;
          this.ready = true;
        }
      } catch {
        if (id === this.detail) this.problem = 'error';
      } finally {
        if (id === this.detail) this.loading = false;
      }
    },
    subset(k) {
      const q = (this.hostQuery || '').trim().toLowerCase();
      return this.report.rows.filter((h) => (k === 'any' || h.state === k)
        && [h.hostname, h.account, h.ip, h.id].join(' ').toLowerCase().includes(q));
    },
    async review() {
      const id = this.detail;
      this.loading = true;
      try {
        const { data } = await axios.post(`${this.path}/review`, {
          confirm: true, digest: this.item.digest,
        });
        if (id !== this.detail) return;
        this.report = data;
        this.hostQuery = '';
        this.group = this.groups.find((k) => this.subset(k).length) || 'any';
        this.resultPage = 1;
      } catch (e) {
        if (id === this.detail) {
          this.problem = e.response && e.response.status === 409 ? 'conflict' : 'error';
        }
      } finally {
        if (id === this.detail) this.loading = false;
      }
    },
    download() {
      const body = JSON.stringify({ advisory: this.item, report: this.report }, null, 2);
      const url = URL.createObjectURL(new Blob([body], { type: 'application/json' }));
      const link = document.createElement('a');
      link.href = url;
      link.download = `${this.item.id.replace(':', '-')}-rocky${this.item.major}.json`;
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    },
  },
};
</script>

<style scoped lang="scss">
.rocky, .review {

  background:var(--ops-surface); color:var(--ops-ink); font-size:14px;
  p { color:var(--ops-muted); margin:7px 0 14px; }
  .mono, .cves span { font:13px ui-monospace, monospace; }
  small { display:block; font-size:13px; color:var(--ops-muted); margin-top:3px; }
  .scroll { overflow:auto; }
  table { width:100%; border-collapse:collapse; font-size:14px; text-align:left; }
  td, th { white-space:nowrap; padding:13px 16px; border-bottom:1px solid var(--ops-edge); }
  th { background:var(--ops-canvas); font-size:12px; color:var(--ops-muted); font-weight:600; }
  .tabs { display:flex; overflow:auto; gap:4px; padding:0 10px; }
  .tabs button {
    padding:14px; border-bottom:3px solid transparent; white-space:nowrap; color:var(--ops-muted);
    &:hover { color:var(--ops-accent); }
    &.active { color:var(--ops-accent); border-color:var(--ops-accent); font-weight:600; }
  }
  .tabs b, .mono b, .os, .badge, .cves span {
    background:var(--ops-canvas); border-radius:6px; padding:4px 8px; font-size:12px;
    color:var(--ops-muted); letter-spacing:0; line-height:1.5;
  }
  .os { font-weight:600; }
  .badge {
    font-weight:600;
    &.critical, &.below { color:#b32540; background:#ffe6ea; }
    &.important, &.review, &.reboot { color:#975012; background:#ffefd5; }
    &.fixed { color:#067155; background:#d8f6ec; }
  }
  .empty { padding:52px 18px; text-align:center; color:var(--ops-muted); }
}
.rocky {
  background:var(--ops-canvas);
  header { display:flex; align-items:center; justify-content:space-between; gap:14px; }
  h2 { font-size:22px; font-weight:600; }
  .actions { flex-shrink:0; display:flex; flex-wrap:wrap; gap:10px; }
  .source { display:flex; align-items:center; gap:10px; color:var(--ops-muted);
    font-size:13px; margin:2px 0 22px; flex-wrap:wrap; }
  section { background:var(--ops-surface); border:1px solid var(--ops-edge); border-radius:12px;
    overflow:hidden; }
  .tools { padding:18px 20px 4px; display:grid; grid-template-columns:1fr 210px; gap:14px; }
  .tools .v-input { min-width:0; font-size:14px; }
  tbody tr { cursor:pointer; &:hover { background:var(--ops-tint); } }
  td button { color:var(--ops-accent); font-weight:600; }
  td small { white-space:normal; min-width:215px; max-width:420px; }
  @media(max-width:1140px) {
    header { flex-direction:column; align-items:flex-start; margin-bottom:18px; }
    .tools { grid-template-columns:1fr; padding:12px; }
    .tabs button, td, th { padding:10px; }
  }
  @media(max-width:500px) {
    .tabs { padding:0; gap:0; }
    .tabs button { flex:1; padding:10px 2px; font-size:13px; }
    .tabs b { display:block; width:fit-content; margin:5px auto 0; padding:1px 6px; }
  }
}
.review {
  .v-card__title, .line { display:flex; gap:12px; align-items:center; flex-wrap:wrap; }
  .v-card__text { color:var(--ops-ink); }
  .v-card__actions { padding:14px 24px; border-top:1px solid var(--ops-edge); flex-wrap:wrap; }
  .cves { display:flex; flex-wrap:wrap; gap:6px; margin:16px 0; max-height:94px; overflow:auto; }
  .fixes { max-height:180px; border:1px solid var(--ops-edge); margin-top:12px; border-radius:8px; }
  .hint { background:var(--ops-tint); padding:14px; border-radius:8px; margin:18px 0 0;
    overflow-wrap:anywhere; line-height:1.7; }
  .evidence { background:var(--ops-canvas); font-size:13px; white-space:normal; }
  summary { cursor:pointer; color:var(--ops-accent); }
  .pkg { display:grid; grid-template-columns:1fr 1.3fr 1.3fr 1fr; gap:8px; padding:6px 0;
    overflow-wrap:anywhere; border-top:1px solid var(--ops-edge); }
  td, th { padding:10px; }
  @media(max-width:680px) {
    .v-card__actions { padding:8px; gap:8px; }
    .pkg { grid-template-columns:1fr 1fr; }
    .v-card__title { font-size:16px; padding:12px; gap:6px; }
  }
}
</style>
