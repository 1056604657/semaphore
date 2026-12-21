<template>
  <div class="ops-page assets">
    <OpsPageHeader icon="mdi-server-network" :title="label('title')">
      <CloudAccounts v-if="manager" :key="projectId" :project-id="projectId" @changed="init" />
      <v-btn icon :aria-label="label('read')" :title="label('read')"
        :disabled="loading" @click="init">
        <v-icon>mdi-refresh</v-icon>
      </v-btn>
    </OpsPageHeader>
    <main>
      <v-alert v-if="error" type="error" outlined>
        {{ label('error') }}
        <v-btn text @click="init">{{ label('retry') }}</v-btn>
      </v-alert>
      <v-progress-linear v-if="loading" indeterminate />
      <div v-if="!inventories.length && !loading && !error" class="empty">
        <v-icon size="42">mdi-cloud-outline</v-icon>
        <p>{{ label('none') }}</p>
        <v-btn color="primary" :to="'/project/' + projectId + '/inventory'">
          {{ label('inventory') }}
        </v-btn>
      </div>
      <template v-if="inventory">
        <header>
          <div class="source">
            <v-select dense hide-details outlined v-model="inventory" :items="inventories"
              item-text="name" item-value="id" :disabled="loading" @change="switchSource" />
            <span class="demo" v-if="snapshot.demo">{{ label('demo') }}</span>
          </div>
          <div class="sync">
            <v-btn v-if="canScript" outlined color="primary" :disabled="!picked.length"
              @click="runSelection" data-testid="asset-script">
              <v-icon left small>mdi-console-line</v-icon>
              {{ $t('batch.title') }} · {{ picked.length }}
            </v-btn>
            <span v-if="snapshot.synced">
              {{ label('last') }} · {{ date(snapshot.synced) }}
            </span>
            <span v-else>{{ label('never') }}</span>
            <v-btn v-if="manager" depressed color="primary" :disabled="loading"
              :loading="syncing" data-testid="asset-sync" @click="load(true)">
              <v-icon left small>mdi-sync</v-icon>{{ label('sync') }}
            </v-btn>
          </div>
        </header>
        <div class="meta">
          <span v-if="snapshot.sources">{{ label('sources', { n: snapshot.sources }) }}</span>
          <span>{{ label('syncHelp') }}</span>
        </div>
        <v-alert outlined type="warning" v-if="snapshot.failed && snapshot.failed.length">
          {{ label('partial') }} {{ snapshot.failed.join(', ') }}
        </v-alert>
        <div class="metrics">
          <button v-for="m in metrics" :key="m.key" :class="{ active: filter === m.key }"
            :aria-pressed="filter === m.key" @click="filter = m.key; page = 1">
            <v-icon :color="m.color" size="21">{{ m.icon }}</v-icon>
            <span>{{ label(m.key) }}</span><strong>{{ m.count }}</strong>
          </button>
        </div>
        <section>
          <div class="filters">
            <v-text-field outlined dense clearable hide-details prepend-inner-icon="mdi-magnify"
              :placeholder="label('search')" v-model="query" @input="page = 1" />
            <v-select v-for="field in fields" :key="field" dense outlined clearable
              :label="label(field)" :items="options(field)" v-model="filters[field]"
              hide-details @change="page = 1" />
          </div>
          <div class="scroll" v-if="filtered.length">
            <table>
              <thead><tr>
                <th v-if="canScript">
                  <input type="checkbox" :aria-label="$t('batch.page')" :checked="pagePicked"
                    :disabled="!eligible.length" @change="togglePage" />
                </th>
                <th v-for="key in columns" :key="key">{{ label(key) }}</th>
                <th>SSH</th><th>{{ label('inspectedAt') }}</th><th></th>
              </tr></thead>
              <tbody>
                <tr v-for="h in visible" :key="h.key" @click="open(h)">
                  <td v-if="canScript" @click.stop>
                    <input type="checkbox" :aria-label="h.hostname" :value="h.key"
                      v-model="picked" :disabled="!eligible.includes(h)" />
                  </td>
                  <td>
                    <button class="hostname" @click.stop="open(h)">{{ h.hostname || h.id }}</button>
                    <small class="ip">{{ h.ip || '—' }}</small>
                  </td>
                  <td>{{ h.account }}<small>{{ cloud(h) }}</small></td>
                  <td>{{ h.region }}<small v-if="h.zone">{{ h.zone }}</small></td>
                  <td><span class="pill" :class="state(h)">{{ status(h) }}</span></td>
                  <td>{{ size(h) }}
                    <small v-if="h.facts && h.facts.root_percent != null">
                      / · {{ h.facts.root_percent }}%
                    </small>
                  </td>
                  <td>{{ operatingSystem(h) || '—' }}
                    <small v-if="h.facts">{{ h.facts.kernel }}</small>
                  </td>
                  <td><span :class="h.ssh">{{ h.ssh ? label(h.ssh) : '—' }}</span></td>
                  <td>{{ h.inspected ? date(h.inspected) : label('empty') }}</td>
                  <td><v-icon small>mdi-chevron-right</v-icon></td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="empty" v-else-if="!loading && !error">
            <v-icon size="38">mdi-server-outline</v-icon>
            <p v-if="rows.length">{{ label('noMatch') }}</p>
            <p v-else-if="snapshot.synced">{{ label('noMatch') }}</p>
            <p v-else>{{ label(manager ? 'start' : 'viewer') }}</p>
            <v-btn v-if="rows.length" text color="primary" @click="reset">
              {{ label('clear') }}
            </v-btn>
          </div>
          <footer v-if="filtered.length">
            <span>{{ label('count', { n: filtered.length }) }}</span>
            <v-pagination v-model="page" :length="Math.ceil(filtered.length / 15)"
              :total-visible="5" />
          </footer>
        </section>
      </template>
    </main>
    <v-dialog :value="!!selected" max-width="620" scrollable
      @input="selected = null">
      <v-card v-if="selected" class="detail">
        <v-card-title>
          <div>{{ selected.hostname || selected.id }}
            <small class="ip">{{ selected.ip }}</small></div>
          <v-spacer />
          <v-btn v-if="user && user.can_read_audit_log && !snapshot.demo"
            small text color="primary" :to="{
              path: '/project/' + projectId + '/host-audit',
              query: { instance: selected.id },
            }">
            <v-icon small left>mdi-history</v-icon>{{ $t('hostAudit.title') }}
          </v-btn>
          <v-btn icon :aria-label="label('close')" @click="selected = null">
            <v-icon>mdi-close</v-icon>
          </v-btn>
        </v-card-title>
        <v-tabs v-model="tab" grow>
          <v-tab v-for="name in ['overview', 'packages', 'history']" :key="name">
            {{ label(name) }}
          </v-tab>
        </v-tabs>
        <v-card-text>
          <div v-if="tab === 0">
            <v-alert v-if="selected.state !== 'current'" type="warning" text>
              {{ status(selected) }} · {{ label('lastKnown') }}
            </v-alert>
            <div v-for="group in details" :key="group.title">
              <h3>{{ label(group.title) }}</h3>
              <dl>
                <div v-for="(value, key) in group.values" :key="key">
                  <dt>{{ label(key) }}</dt><dd>{{ value || '—' }}</dd>
                </div>
              </dl>
            </div>
            <p v-if="!selected.inspected" class="hint">
              {{ label(snapshot.demo ? 'demoHint' : 'hint') }}
            </p>
          </div>
          <div v-if="tab === 1">
            <p v-if="!selected.package_task" class="hint">
              {{ label(snapshot.demo ? 'demoHint' : 'packageHint') }}
            </p>
            <template v-else>
              <p>{{ date(selected.package_time) }} · {{ label('task') }}
                #{{ selected.package_task }} · {{ selected.package_count }} RPM</p>
              <v-text-field dense outlined clearable v-model="packageQuery"
                @input="packagePage = 1" :label="label('findPackage')" hide-details />
              <v-progress-linear v-if="fetching" indeterminate />
              <v-alert v-if="packageError" type="error">{{ label('error') }}</v-alert>
              <table>
                <thead><tr><th>RPM</th><th>{{ label('version') }}</th>
                  <th>{{ label('arch') }}</th></tr></thead>
                <tbody>
                  <tr v-for="(pkg, i) in shownPackages" :key="i">
                    <td>{{ pkg.name }}</td><td>{{ pkg.version }}</td><td>{{ pkg.arch }}</td>
                  </tr>
                </tbody>
              </table>
              <v-pagination v-if="matches.length > 20" :length="Math.ceil(matches.length / 20)"
                v-model="packagePage" :total-visible="5" />
            </template>
          </div>
          <div v-if="tab === 2">
            <div class="event" v-for="(e, i) in selected.history" :key="i">
              <v-icon size="18" color="primary">mdi-history</v-icon>
              <div>
                <b>{{ label(e.kind) }}</b>
                <span v-if="e.fields"> · {{ e.fields.map(k => label(k)).join(', ') }}</span>
                <small>{{ date(e.at) }} · {{ label('user') }} #{{ e.user }}
                  <span v-if="e.task"> · {{ label('task') }} #{{ e.task }}</span>
                </small>
              </div>
            </div>
          </div>
        </v-card-text>
      </v-card>
    </v-dialog>
  </div>
</template>

<script>
import CloudAccounts from '@/components/CloudAccounts.vue';
import OpsPageHeader from '@/components/OpsPageHeader.vue';
import axios from 'axios';
import PermissionsCheck from '@/components/PermissionsCheck';
import { USER_PERMISSIONS } from '@/lib/constants';

export default {
  components: { OpsPageHeader, CloudAccounts },
  mixins: [PermissionsCheck],
  props: { projectId: Number, user: Object },
  data() {
    return {
      inventory: null,
      scriptInventory: null,
      picked: [],
      inventories: [],
      loading: false,
      syncing: false,
      error: false,
      snapshot: {},
      query: '',
      filter: 'all',
      filters: {},
      page: 1,
      request: 0,
      columns: ['host', 'cloud', 'region', 'status', 'size', 'os'],
      fields: ['provider', 'account', 'region', 'osFilter'],
      selected: null,
      tab: 0,
      fetching: false,
      packageError: false,
      packages: null,
      packageQuery: '',
      packagePage: 1,
    };
  },
  computed: {
    canScript() {
      return !this.snapshot.demo && !!this.inventory && this.scriptInventory === this.inventory;
    },
    eligible() {
      return this.visible.filter((h) => this.state(h) === 'running' && h.ip && !h.blocked);
    },
    pagePicked() {
      return !!this.eligible.length && this.eligible.every((h) => this.picked.includes(h.key));
    },
    manager() {
      return this.can(USER_PERMISSIONS.manageProjectResources);
    },
    url() {
      return `/api/project/${this.projectId}/inventory`;
    },
    endpoint() {
      if (this.inventory === 'project') return `/api/project/${this.projectId}/cloud-assets`;
      return `${this.url}/${this.inventory}/assets`;
    },
    rows() {
      return Object.entries(this.snapshot.rows || {}).map(([key, h]) => ({
        ...h, key, provider: this.cloud(h), osFilter: this.operatingSystem(h),
      })).sort((a, b) => a.hostname.localeCompare(b.hostname));
    },
    metrics() {
      return [
        ['all', 'mdi-server-network', '#5286ed'],
        ['running', 'mdi-play-circle-outline', '#16a579'],
        ['stopped', 'mdi-stop-circle-outline', '#8695ac'],
        ['attention', 'mdi-alert-circle-outline', '#e29a26'],
        ['inspected', 'mdi-clipboard-check-outline', '#9871dc'],
      ].map(([key, icon, color]) => ({
        key, icon, color, count: this.rows.filter((h) => this.inGroup(h, key)).length,
      }));
    },
    filtered() {
      const q = (this.query || '').trim().toLowerCase();
      return this.rows.filter((h) => this.inGroup(h, this.filter)
        && this.fields.every((f) => !this.filters[f] || h[f] === this.filters[f])
        && [h.hostname, h.ip, h.id, h.account, ...(h.tags || [])]
          .join(' ').toLowerCase().includes(q));
    },
    visible() {
      return this.filtered.slice((this.page - 1) * 15, this.page * 15);
    },
    details() {
      const h = this.selected;
      const f = h.facts || {};
      return [
        {
          title: 'info',
          values: {
            provider: this.cloud(h),
            account: h.account,
            id: h.id,
            status: this.status(h),
            region: h.region,
            zone: h.zone,
            size: this.size(h),
            seen: this.date(h.seen),
          },
        },
        {
          title: 'inspection',
          values: {
            checked: h.ssh ? `${this.label(h.ssh)} · ${this.date(h.checked)}` : '',
            inspectedAt: this.date(h.inspected),
            os: h.osFilter,
            arch: f.arch,
            kernel: f.kernel,
            disk: f.root_percent == null ? '' : `${f.root_percent}%`,
          },
        },
      ];
    },
    matches() {
      const q = (this.packageQuery || '').trim().toLowerCase();
      return (this.packages || []).filter((p) => [p.name, p.version, p.arch]
        .join(' ').toLowerCase().includes(q));
    },
    shownPackages() {
      return this.matches.slice((this.packagePage - 1) * 20, this.packagePage * 20);
    },
  },
  watch: {
    snapshot() { this.picked = []; },
    projectId: { immediate: true, handler: 'init' },
    async tab(value) {
      const host = this.selected;
      if (value !== 1 || !host || !host.package_task || this.packages || this.fetching) return;
      this.fetching = true;
      this.packageError = false;
      try {
        const { data } = await axios.get(`${this.endpoint}/${host.key}/packages`);
        if (host === this.selected) this.packages = data;
      } catch {
        if (host === this.selected) this.packageError = true;
      } finally {
        if (host === this.selected) this.fetching = false;
      }
    },
  },
  methods: {
    label(key, params) { return this.$t(`assets.${key}`, params); },
    date(value) {
      return value ? new Date(value).toLocaleString(this.$i18n.locale.replace('_', '-'), {
        month: 'short', day: 'numeric', year: 'numeric', hour: '2-digit', minute: '2-digit',
      }) : '';
    },
    cloud(h) { return this.label(h.provider === 'volcengine' ? 'volc' : 'baidu'); },
    operatingSystem(h) { return h.facts ? [h.facts.os, h.facts.version].join(' ') : ''; },
    size(h) {
      return h.cpu && h.memory_gb
        ? `${this.label('cores', { n: h.cpu })} / ${h.memory_gb} GB` : (h.spec || '—');
    },
    state(h) {
      if (h.state !== 'current') return h.state;
      return (h.status || '').toLowerCase();
    },
    status(h) {
      const key = this.state(h);
      return ['running', 'stopped', 'missing', 'unknown'].includes(key)
        ? this.label(key) : (h.status || '—');
    },
    inGroup(h, key) {
      if (key === 'all') return true;
      if (key === 'inspected') return !!h.inspected;
      if (key === 'attention') return h.state !== 'current' || h.ssh === 'unreachable';
      return this.state(h) === key;
    },
    options(field) {
      return [...new Set(this.rows.map((h) => h[field]).filter(Boolean))].sort();
    },
    open(h) {
      this.selected = h;
      this.fetching = false;
      this.packages = null;
      this.packagePage = 1;
      this.packageQuery = '';
      this.tab = 0;
    },
    reset() {
      this.page = 1;
      this.query = '';
      this.filters = {};
      this.filter = 'all';
    },
    togglePage() {
      const keys = this.eligible.map((h) => h.key);
      this.picked = this.pagePicked ? this.picked.filter((k) => !keys.includes(k))
        : [...new Set([...this.picked, ...keys])];
    },
    runSelection() {
      const targets = this.rows.filter((h) => this.picked.includes(h.key))
        .map(({
          id, account, region, hostname, ip,
        }) => ({
          id, account, region, hostname, ip,
        }));
      this.$router.push({ name: 'batch-scripts', params: { projectId: this.projectId, targets } });
    },
    async init() {
      this.scriptInventory = null;
      const project = this.projectId;
      axios.get(`/api/project/${project}/scripts`).then(({ data }) => {
        if (this.projectId === project && data.enabled) this.scriptInventory = data.inventory_id;
      }).catch(() => {});
      const id = this.request + 1;
      this.request = id;
      this.loading = true;
      this.syncing = false;
      this.error = false;
      this.selected = null;
      this.snapshot = {};
      this.inventories = [];
      const previous = this.inventory;
      this.inventory = null;
      try {
        const [{ data }, directory] = await Promise.all([
          axios.get(`${this.url}?app=ansible`),
          axios.get(`/api/project/${this.projectId}/cloud-accounts`),
        ]);
        if (this.request !== id) return;
        this.inventories = (data || []).filter((i) => i.type === 'bcc');
        if (directory.data.accounts.length) {
          this.inventories.unshift({ id: 'project', name: this.$t('bcc.allAccounts') });
        }
        const item = this.inventories.find((i) => i.id === previous) || this.inventories[0];
        if (item) {
          this.inventory = item.id;
          this.switchSource();
        } else this.loading = false;
      } catch {
        if (this.request === id) {
          this.loading = false;
          this.error = true;
        }
      }
    },
    switchSource() {
      this.snapshot = {};
      this.reset();
      this.load(false);
    },
    async load(sync) {
      const id = this.request + 1;
      this.request = id;
      this.loading = true;
      this.syncing = sync;
      this.error = false;
      try {
        const { data } = sync ? await axios.post(this.endpoint) : await axios.get(this.endpoint);
        if (this.request === id) {
          this.selected = null;
          this.snapshot = data;
          this.page = 1;
        }
      } catch {
        if (this.request === id) this.error = true;
      } finally {
        if (this.request === id) {
          this.loading = false;
          this.syncing = false;
        }
      }
    },
  },
};
</script>

<style scoped lang="scss">
.assets, .detail {

  color: var(--ops-ink);
  background: var(--ops-surface);
  font-size: 14px;
  small { display:block; color:var(--ops-muted); font-size:12px; line-height:1.6; }
  .ip { font-family:ui-monospace, monospace; letter-spacing:.2px; }
  table { border-collapse:collapse; width:100%; font-size:13px; text-align:left; }
  td, th { padding:11px 14px; border-bottom:1px solid var(--ops-edge); }
  th { background:var(--ops-canvas); color:var(--ops-muted); font-size:12px; font-weight:600; }
}
.assets {
  background:var(--ops-canvas);

  header, .source, .sync, .meta, footer { display:flex; align-items:center; gap:14px; }
  header, .meta, footer { justify-content:space-between; }
  .source .v-input { max-width:300px; background:var(--ops-surface); }
  .meta, .sync, footer { font-size:13px; color:var(--ops-muted); }
  .meta { margin:10px 0 24px; }
  .demo, .pill {
    font-weight:500; font-size:12px; padding:4px 9px; background:var(--ops-canvas);
    border-radius:6px; white-space:nowrap; color:var(--ops-muted);
  }
  .demo, .missing, .unknown { color:#a3630f; background:#fff3d7; }
  .metrics {
    display:grid; grid-template-columns:repeat(5,minmax(0,1fr)); gap:14px; margin-bottom:22px;
    button {
      display:grid; grid-template-columns:24px 1fr; align-items:center; gap:4px 9px;
      text-align:left; padding:16px; background:var(--ops-surface);
      border:1px solid var(--ops-edge);
      border-radius:12px; color:var(--ops-muted); font-size:13px; font-weight:500;
      transition:background .16s;
      &:hover, &.active {
        background:var(--ops-tint); border-color:var(--ops-accent); color:var(--ops-accent);
      }
    }
    strong { grid-column:2; font-size:27px; font-weight:600; color:var(--ops-ink);
      line-height:1.2; }
  }
  section, .empty { background:var(--ops-surface); border-radius:12px; }
  section { border:1px solid var(--ops-edge); overflow:hidden; }
  .empty { padding:64px 10px; text-align:center; color:var(--ops-muted); p { margin-top:14px; } }
  .filters {
    display:grid; grid-template-columns:2.5fr repeat(4,minmax(120px,1fr)); gap:12px;
    padding:18px;
    .v-input { min-width:0; font-size:14px; }
  }
  .scroll { overflow:auto; }
  td, th { white-space:nowrap; }
  td { max-width:240px; overflow:hidden; text-overflow:ellipsis; }
  td:first-child, th:first-child { padding-left:20px; }
  tbody tr { cursor:pointer; &:hover { background:var(--ops-tint); } }
  .hostname { font-size:14px; color:var(--ops-accent); font-weight:600; }
  .pill::before {
    display:inline-block; content:''; width:6px; height:6px; background:currentColor;
    margin-right:6px; vertical-align:2px; border-radius:50%;
  }
  .running { color:#087456; background:#def8ed; }
  .reachable { color:#17a07c; }
  .unreachable { color:#e35b52; }
  footer { padding:12px 16px; }
  @media(max-width:1200px) {
    .sync { flex-wrap:wrap; justify-content:flex-end; gap:8px; }
    .sync > span { flex-basis:100%; order:1; text-align:right; }
    .source { flex-wrap:wrap; }
  }
  @media(max-width:1100px) {
    .filters { grid-template-columns:repeat(4,minmax(0,1fr)); }
    .filters > :first-child { grid-column:1/-1; }
    .metrics { gap:6px; button { padding:12px 7px; gap:4px; } }
  }
  @media(max-width:760px) {
    .sync > span { text-align:left; }
    .sync .v-btn { flex:auto; padding-inline:10px; }
    header,.meta { align-items:stretch; flex-direction:column; gap:8px; }
    .sync, .source { justify-content:space-between; }
    .metrics { grid-template-columns:repeat(2,minmax(0,1fr)); }
    .metrics button:first-child { grid-column:1/-1; grid-template-columns:24px 1fr auto; }
    .metrics strong { grid-column:auto; font-size:22px; }
    .metrics button { grid-template-columns:24px 1fr auto; }
    .metrics button:not(:first-child) { grid-template-columns:24px 1fr; }
    .metrics button:not(:first-child) strong { grid-column:2; }
    .filters { grid-template-columns:1fr 1fr; gap:10px; padding:12px; }
    footer { flex-wrap:wrap; justify-content:center; }
  }
}
.detail {
  .v-card__title { word-break:break-word; padding-bottom:12px; }
  .v-card__text { padding-top:20px !important; min-height:300px; color:var(--ops-ink); }
  h3 { margin:8px 0 12px; font-size:15px; }
  dl { display:grid; grid-template-columns:1fr 1fr; gap:12px; margin-bottom:20px; }
  dt { color:var(--ops-muted); font-size:12px; }
  dd, td { overflow-wrap:anywhere; }
  .hint { background:var(--ops-tint); padding:14px; border-radius:8px; }
  .event { display:flex; gap:12px; border-bottom:1px solid var(--ops-edge); padding:12px 0; }
  @media(max-width:540px) {
    dl { grid-template-columns:1fr; }
    td, th { padding:8px 4px; }
  }
}
</style>
