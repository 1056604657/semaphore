<template>
  <section v-if="mode !== 'native'" :class="{ 'run-targets': mode === 'cloud' }">
    <v-progress-linear v-if="mode === 'loading'" indeterminate />
    <v-alert v-else-if="mode === 'error'" text dense color="error">
      {{ $t('bcc.setupError') }}
      <v-btn text small @click="describe">{{ $t('bcc.retry') }}</v-btn>
    </v-alert>
    <template v-else>
      <div class="run-list-title">
        <h3 class="run-section"><v-icon size="19">mdi-server-outline</v-icon>
          {{ $t('bcc.targets') }}<span class="run-total">{{ targets.length }}</span>
        </h3>
        <v-btn v-if="targets.length" outlined color="primary" :disabled="disabled"
          @click="open()" data-testid="bcc-open">
          <v-icon left small>mdi-plus</v-icon>{{ $t('bcc.editSelection') }}
        </v-btn>
      </div>
      <div class="run-empty" v-if="!targets.length">
        <ServerIllustration />
        <strong>{{ $t('bcc.blank') }}</strong>
        <p>{{ $t('bcc.blankHint') }}</p>
        <v-btn depressed color="primary" @click="open()" data-testid="bcc-open">
          <v-icon left>mdi-plus</v-icon>{{ $t('bcc.choose') }}
        </v-btn>
      </div>
      <template v-else>
        <div class="run-list-tools">
          <label class="run-search" for="target-search">
            <v-icon size="18">mdi-magnify</v-icon>
            <input type="search" id="target-search"
              v-model="review" :aria-label="$t('bcc.reviewSearch')"
              :placeholder="$t('bcc.reviewSearch')" @keydown.enter.prevent />
          </label>
          <v-btn text small :disabled="disabled" @click="clearAll">
            <v-icon left small>mdi-trash-can-outline</v-icon>{{ $t('bcc.clear') }}
          </v-btn>
        </div>
        <div class="run-review">
          <table>
            <thead>
              <tr>
                <th>{{ $t('bcc.hostname') }}</th>
                <th>{{ $t('bcc.ip') }}</th>
                <th>{{ $t(providers.length > 1 ? 'bcc.cloudAccount' : 'bcc.account') }}</th>
                <th>{{ $t('bcc.region') }}</th>
                <th><span class="sr-only">{{ $t('bcc.remove') }}</span></th>
              </tr>
            </thead>
            <tbody class="bcc-summary">
              <tr v-for="h in reviewed" :key="identity(h)">
                <td><span class="run-host">{{ h.hostname }}</span>
                  <small>{{ accountLabel(h) }} · {{ h.region }}</small>
                </td>
                <td class="bcc-ip">{{ h.ip }}</td>
                <td>{{ accountLabel(h) }}</td>
                <td>{{ h.region }}</td>
                <td>
                  <v-btn icon small :disabled="disabled"
                    :aria-label="$t('bcc.remove') + ' ' + h.hostname"
                    @click="$emit('change', targets.filter(t => t !== h))">
                    <v-icon size="17">mdi-close</v-icon>
                  </v-btn>
                </td>
              </tr>
            </tbody>
          </table>
          <div v-if="!reviewed.length" class="run-no-match">
            {{ $t('bcc.empty') }}
            <v-btn text small color="primary" @click="review = ''">
              {{ $t('credentialReset') }}
            </v-btn>
          </div>
        </div>
        <div class="run-list-note">
          <v-icon size="16">mdi-information-outline</v-icon>
          {{ review ? $tc('bcc.matchCount', reviewed.length, { n: reviewed.length })
            : $t('bcc.verify') }}
        </div>
      </template>
    </template>

    <v-dialog v-model="visible" max-width="1110" :fullscreen="$vuetify.breakpoint.xsOnly"
      content-class="bcc-modal" :retain-focus="true" @keydown.enter.stop>
      <v-card class="bcc-picker" v-if="visible">
        <header class="bcc-head">
          <v-avatar color="primary" size="40" rounded>
            <v-icon dark>mdi-cloud-outline</v-icon>
          </v-avatar>
          <div class="ml-3">
            <h2>{{ $t('bcc.choose') }}</h2>
            <div class="text-caption">
              {{ $tc('bcc.sources', sourceCount, { n: sourceCount }) }}
              <span v-if="updated"> · {{ updated }}</span>
            </div>
          </div>
          <v-spacer />
          <CloudSourceMenu :value="provider" :providers="providers" @select="switchSource" />
          <v-btn text color="primary" :loading="busy" @click="refresh()"
            class="bcc-refresh" :aria-label="$t('bcc.refresh')">
            <v-icon left small>mdi-refresh</v-icon><span>{{ $t('bcc.refresh') }}</span>
          </v-btn>
          <v-btn icon :aria-label="$t('cancel')" @click="visible = false">
            <v-icon>mdi-close</v-icon>
          </v-btn>
        </header>
        <v-progress-linear :active="busy" :indeterminate="!total || !!retrying"
          :value="total ? completed * 100 / total : 0" height="3" />
        <div v-if="busy && !demo" class="bcc-progress" role="status">
          <span v-if="retrying">{{ $t('bcc.retrying', { source: retrying }) }}</span>
          <span v-else-if="total">{{ $t('bcc.progress', { done: completed, total }) }}</span>
          <span v-else>{{ $t('bcc.loading') }}</span>
          <span v-if="pending">{{ $t('bcc.refreshing') }}</span>
          <span v-else-if="completed">
            {{ $tc('bcc.found', hosts.length, { n: hosts.length }) }}
          </span>
        </div>
        <div class="bcc-notice"
          v-if="demo || error || failed.length || stale.length || draft.length > 1000">
          <div v-if="draft.length > 1000" role="alert">{{ $t('bcc.maximum') }}</div>
          <div v-if="demo">{{ $t('bcc.previewHelp') }}</div>
          <div v-if="error" role="alert">{{ $t('bcc.failed') }}</div>
          <div v-for="b in failed" :key="b.index" class="bcc-failure" role="alert">
            <span>{{ $t('bcc.failure') }} · {{ b.account }}
              <template v-if="b.region"> / {{ b.region }}</template>
            </span>
            <v-btn v-if="revision" small text color="primary" :disabled="busy" @click="refresh(b)">
              {{ $t('bcc.retry') }}
            </v-btn>
          </div>
          <div v-if="stale.length" role="alert">{{ $t('bcc.changed') }}
            {{ stale.map(h => h.hostname).join($t('bcc.separator')) }}
            <v-btn small text color="error" @click="discardStale">{{ $t('bcc.remove') }}</v-btn>
          </div>
        </div>
        <div class="bcc-tools">
          <v-text-field dense outlined hide-details clearable v-model="query"
            prepend-inner-icon="mdi-magnify" :placeholder="$t('bcc.search')"
            :aria-label="$t('bcc.search')" @keydown.enter.prevent />
          <v-autocomplete dense outlined hide-details clearable :items="accounts"
            v-model="account" :label="$t('bcc.account')" />
          <v-select dense outlined hide-details clearable :items="regions"
            v-model="region" :label="$t('bcc.region')" />
          <v-btn outlined color="primary" @click="toggleManual" :disabled="busy || error">
            <v-icon left small>mdi-keyboard-outline</v-icon>{{ $t('bcc.manual') }}
          </v-btn>
        </div>
        <div v-if="manual" class="bcc-entry">
          <v-textarea dense outlined auto-grow rows="2" hide-details :label="$t('bcc.paste')"
            v-model="raw" @input="missing = []" />
          <v-btn depressed color="primary" :disabled="busy || error || !raw.trim()"
            @click="addInput">{{ $t('bcc.match') }}</v-btn>
          <div class="error--text" v-if="missing.length">
            {{ $t('bcc.missing') }} {{ missing.join($t('bcc.separator')) }}
          </div>
        </div>
        <div class="bcc-body">
          <div class="bcc-results">
            <div class="bcc-table" ref="table">
              <table>
                <thead><tr>
                  <th><input type="checkbox" :aria-label="$t('bcc.selectPage')"
                    :title="$t('bcc.selectPage')" :checked="pageFull" :disabled="!eligible.length"
                    :indeterminate.prop="pagePartial" @change="togglePage" /></th>
                  <th>{{ $t('bcc.hostname') }}</th>
                  <th>{{ $t('bcc.ip') }}</th>
                  <th>{{ $t(providers.length > 1 ? 'bcc.cloudAccount' : 'bcc.account') }}</th>
                  <th>{{ $t('bcc.region') }}</th>
                  <th>{{ $t('bcc.status') }}</th>
                </tr></thead>
                <tbody>
                  <tr v-for="(h, i) in rows" :key="identity(h) + i"
                    :class="{chosen: selected.has(identity(h)), disabled: !!h.blocked}"
                    @click="toggle(h)">
                    <td><input type="checkbox" :disabled="!!h.blocked"
                      :checked="selected.has(identity(h))" :aria-label="h.hostname + ' ' + h.ip"
                      @click.stop @change="toggle(h)" /></td>
                    <td class="bcc-name">{{ h.hostname || '—' }}
                      <small class="bcc-source">{{ accountLabel(h) }} · {{ h.region }}</small>
                    </td>
                    <td class="bcc-ip">{{ h.ip || '—' }}</td>
                    <td>{{ accountLabel(h) }}</td>
                    <td>{{ h.region }}</td>
                    <td><span :class="['bcc-state', { live: !h.blocked && !h.pending }]">
                      {{ h.pending ? $t('bcc.cached') : status(h) }}
                    </span></td>
                  </tr>
                </tbody>
              </table>
              <div v-if="!rows.length" class="bcc-empty">
                <v-icon size="36" class="mb-3">mdi-server-network</v-icon>
                <div>{{ $t(busy ? 'bcc.loading' : 'bcc.empty') }}</div>
                <v-btn v-if="query || account || region" text color="primary"
                  @click="resetFilters">{{ $t('credentialReset') }}</v-btn>
              </div>
            </div>
            <div class="bcc-pages">
              <span>{{ $tc('bcc.count', results.length, { n: results.length }) }}</span>
              <v-spacer />
              <v-btn icon small :disabled="page === 1" :aria-label="$t('bcc.prev')"
                @click="page--"><v-icon>mdi-chevron-left</v-icon></v-btn>
              <span>{{ page }} / {{ pages }}</span>
              <v-btn icon small :disabled="page >= pages" :aria-label="$t('bcc.next')"
                @click="page++"><v-icon>mdi-chevron-right</v-icon></v-btn>
            </div>
          </div>
          <aside>
            <div class="d-flex align-center mb-2">
              <strong>{{ $t('bcc.selected', { n: draft.length }) }}</strong><v-spacer />
              <v-btn small text color="primary" :disabled="!draft.length"
                @click="draft = []">{{ $t('bcc.clear') }}</v-btn>
            </div>
            <div class="bcc-list">
              <div v-if="!draft.length" class="text-caption">{{ $t('bcc.review') }}</div>
              <div v-for="h in draft" :key="identity(h)" class="bcc-picked">
                <div><strong>{{ h.hostname }}</strong>
                  <div class="bcc-ip">{{ h.ip }}</div>
                  <small>{{ accountLabel(h) }} · {{ h.region }}</small>
                </div>
                <v-btn icon small :aria-label="$t('bcc.remove') + ' ' + h.hostname"
                  @click="remove(h)"><v-icon small>mdi-close</v-icon></v-btn>
              </div>
            </div>
          </aside>
        </div>
        <footer class="bcc-foot">
          <span class="text-caption">{{ $t(busy ? 'bcc.checking' : 'bcc.hint') }}</span><v-spacer />
          <v-btn text @click="visible = false">{{ $t('cancel') }}</v-btn>
          <v-btn depressed color="primary" class="ml-2" data-testid="bcc-confirm"
            :disabled="busy || error || !!stale.length || !draft.length || !!raw.trim()
              || draft.length > 1000"
            @click="confirm">{{ $t('bcc.confirm', { n: draft.length }) }}</v-btn>
        </footer>
      </v-card>
    </v-dialog>
  </section>
</template>
<script>
import axios from 'axios';
import {
  identity, asTarget, filterHosts, matchInput, byProvider, providerOf, selectedProvider,
} from '@/lib/bcc';
import { createPreviewCache, mergeSources, readSources } from '@/lib/bccStream';
import CloudSourceMenu from './CloudSourceMenu.vue';
import ServerIllustration from './ServerIllustration.vue';

export default {
  components: { ServerIllustration, CloudSourceMenu },
  inject: { bccPreview: { default: createPreviewCache } },
  props: {
    targets: Array,
    projectId: [Number, String],
    templateId: Number,
    disabled: Boolean,
  },
  data() {
    return {
      mode: 'loading',
      providers: ['bcc'],
      provider: 'bcc',
      review: '',
      visible: false,
      demo: false,
      busy: false,
      error: false,
      batches: [],
      revision: '',
      retrying: '',
      completed: 0,
      total: 0,
      updated: '',
      draft: [],
      page: 1,
      size: 10,
      query: '',
      account: null,
      region: null,
      manual: false,
      raw: '',
      missing: [],
    };
  },
  computed: {
    hosts() { return mergeSources(this.batches); },
    failed() { return this.batches.filter((b) => b.failed); },
    pending() { return this.batches.some((b) => b.pending); },
    sourceHosts() { return byProvider(this.hosts, this.provider); },
    sourceCount() {
      if (this.provider === 'all' || this.providers.length === 1) return this.total;
      return new Set(this.sourceHosts.map((h) => JSON.stringify([h.account, h.region]))).size;
    },
    reviewed() { return filterHosts(this.targets, this.review); },
    accounts() { return [...new Set(this.sourceHosts.map((h) => h.account))]; },
    regions() { return [...new Set(this.sourceHosts.map((h) => h.region))]; },
    results() { return filterHosts(this.sourceHosts, this.query, this.account, this.region); },
    pages() { return Math.max(1, Math.ceil(this.results.length / this.size)); },
    rows() { return this.results.slice((this.page - 1) * this.size, this.page * this.size); },
    eligible() { return this.rows.filter((h) => !h.blocked); },
    selected() { return new Set(this.draft.map(identity)); },
    pageFull() {
      return !!this.eligible.length && this.eligible.every((h) => this.selected.has(identity(h)));
    },
    pagePartial() {
      return !this.pageFull && this.eligible.some((h) => this.selected.has(identity(h)));
    },
    stale() {
      if (this.busy || this.error) return [];
      const available = new Set(this.hosts.filter((h) => !h.blocked).map(identity));
      return this.draft.filter((h) => !available.has(identity(h)));
    },
  },
  watch: {
    mode(mode) { this.$emit('mode', mode); },
    demo(demo) { this.$emit('demo', demo); },
    targets(value) { if (!value.length) this.review = ''; },
    query() { this.page = 1; },
    account() { this.page = 1; },
    region() { this.page = 1; },
    pages(n) { if (this.page > n) this.page = n; },
    page() { if (this.$refs.table) this.$refs.table.scrollTop = 0; },
    visible(value) {
      if (!value) {
        this.controller?.abort();
        this.batches = [];
      }
    },
  },
  created() { this.describe(); },
  beforeDestroy() { this.controller?.abort(); },
  methods: {
    identity,
    accountLabel(h) {
      if (this.providers.length === 1) return h.account;
      return `${this.$t(`bcc.shortClouds.${providerOf(h)}`)} · ${h.account}`;
    },
    switchSource(provider) {
      this.provider = provider;
      this.resetFilters();
      this.missing = [];
      if (this.$refs.table) this.$refs.table.scrollTop = 0;
    },
    clearAll() {
      this.review = '';
      this.$emit('change', []);
    },
    async requestDescription() {
      this.controller?.abort();
      this.controller = new AbortController();
      const { data } = await axios({
        method: 'post',
        url: `/api/project/${this.projectId}/tasks/targets`,
        params: { describe: 1 },
        data: { template_id: this.templateId },
        signal: this.controller.signal,
        timeout: 32000,
      });
      return data;
    },
    async describe() {
      this.mode = 'loading';
      try {
        const data = await this.requestDescription();
        this.demo = !!data.demo;
        this.providers = this.demo && data.providers?.includes('volcengine')
          ? ['bcc', 'volcengine'] : ['bcc'];
        this.$emit('providers', this.providers);
        this.mode = data.enabled ? 'cloud' : 'native';
      } catch (e) { this.mode = 'error'; }
    },
    open(provider = selectedProvider(this.targets)) {
      if (this.disabled || (provider !== 'all' && !this.providers.includes(provider))) return;
      this.draft = [...this.targets];
      this.switchSource(provider);
      this.manual = false;
      this.raw = '';
      this.missing = [];
      this.visible = true;
      this.refresh();
    },
    async refresh(retry = null) {
      this.controller?.abort();
      const controller = new AbortController();
      this.controller = controller;
      const { signal } = controller;
      this.busy = true;
      this.error = false;
      this.updated = '';
      this.retrying = retry ? `${retry.account} / ${retry.region}` : '';
      if (!retry) {
        this.batches = [];
        this.completed = 0;
        this.total = 0;
        this.revision = '';
      }
      const timer = setTimeout(() => controller.abort(), 32000);
      try {
        const path = `api/project/${this.projectId}/tasks/targets`;
        const url = new URL(path, document.baseURI);
        url.searchParams.set(this.demo ? 'preview_clouds' : 'stream', '1');
        if (retry) {
          url.searchParams.set('retry', retry.index);
          url.searchParams.set('revision', this.revision);
        }
        const response = await fetch(url, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ template_id: this.templateId }),
          signal,
        });
        if (!response.ok) throw new Error('BCC lookup failed');
        if (response.headers.get('content-type')?.includes('application/x-ndjson')) {
          if (this.demo) throw new Error('Inventory changed');
          const expected = retry && { index: retry.index, revision: this.revision };
          await readSources(response.body.getReader(), expected, ({ total, revision }) => {
            if (signal.aborted) return;
            this.total = total;
            this.revision = revision;
            if (!retry) this.batches = this.bccPreview.read(revision);
          }, (batch) => {
            if (signal.aborted) return;
            const i = this.batches.findIndex((b) => b.index === batch.index);
            if (i < 0) this.batches.push(batch);
            else this.$set(this.batches, i, batch);
            if (!retry) this.completed += 1;
          });
          if (signal.aborted) return;
          this.bccPreview.write(this.revision, this.batches);
        } else {
          // Demo inventories and older servers return a single JSON document.
          const data = await response.json();
          if (signal.aborted) return;
          if (!Array.isArray(data.hosts) || !!data.demo !== this.demo
            || data.hosts.some((h) => !this.providers.includes(providerOf(h)))) {
            throw new Error('Inventory changed');
          }
          this.total = data.total;
          this.batches = [{ hosts: data.hosts }, ...(data.failed || []).map((account, i) => ({
            account, region: '', failed: true, hosts: [], index: i,
          }))];
        }
        this.updated = new Date().toLocaleTimeString();
      } catch (e) {
        if (controller !== this.controller || !this.visible) return;
        controller.abort();
        this.batches = [];
        this.error = true;
      } finally {
        clearTimeout(timer);
        if (controller === this.controller) this.busy = false;
      }
    },
    resetFilters() { this.query = ''; this.account = null; this.region = null; this.page = 1; },
    status(h) {
      if (!h.blocked) return this.$t('bcc.running');
      if (h.blocked !== 'inactive') return this.$t(`bcc.${h.blocked}`);
      return h.status === 'Stopped' ? this.$t('bcc.stopped') : h.status;
    },
    add(hosts) {
      this.draft = this.draft.concat(hosts.filter((h) => !this.selected.has(identity(h))));
    },
    remove(host) { this.draft = this.draft.filter((h) => identity(h) !== identity(host)); },
    discardStale() { this.draft = this.draft.filter((h) => !this.stale.includes(h)); },
    toggle(h) {
      if (h.blocked) return;
      if (this.selected.has(identity(h))) this.remove(h);
      else this.add([h]);
    },
    togglePage() {
      if (this.pageFull) this.eligible.forEach(this.remove);
      else this.add(this.eligible);
    },
    toggleManual() {
      this.manual = !this.manual;
      this.raw = '';
      this.missing = [];
    },
    addInput() {
      const { matched, missing } = matchInput(this.sourceHosts, this.raw);
      this.missing = missing;
      if (missing.length) return;
      this.add(matched);
      this.raw = '';
      this.manual = false;
    },
    confirm() {
      this.review = '';
      this.$emit('change', this.draft.map(asTarget));
      this.visible = false;
    },
  },
};
</script>

<style lang="scss">
.bcc-picker {
  --edge: rgba(116, 135, 155, .25);
  --soft: rgba(128, 151, 179, .075);
  --accent: rgba(26, 125, 225, .085);
  .bcc-ip { font: 13px/1.6 ui-monospace, Consolas, monospace; }
}
.bcc-picker {
  display: flex !important;
  flex-direction: column;
  font-size: 14px;
  .bcc-head, .bcc-pages, .bcc-foot, .bcc-picked { display: flex; align-items: center; }
  .bcc-head { padding: 18px 22px; }
  h2 { font-size: 19px; line-height: 1.35; }
  .text-caption, small { opacity: .74; }
  .bcc-progress, .bcc-failure {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 4px 12px;
    overflow-wrap: anywhere;
  }
  .bcc-progress {
    padding: 9px 22px;
    background: var(--tint);
    color: var(--blue);
    font-size: 13px;
  }
  .bcc-notice {
    background: rgba(230, 155, 40, .13);
    border-left: 3px solid #e1a03e;
    padding: 9px 14px;
    margin: 0 22px;
    max-height: 100px;
    overflow: auto;
    font-size: 13px;
  }
  .bcc-tools, .bcc-entry {
    display: grid;
    align-items: center;
    gap: 12px;
    padding: 16px 22px;
    grid-template-columns: minmax(220px, 1fr) 200px 136px auto;
  }
  .bcc-entry {
    grid-template-columns: minmax(0,1fr) auto;
    padding-top: 0;
    max-height: 170px;
    overflow: auto;
    .error--text { grid-column: 1 / -1; overflow-wrap: anywhere; }
  }
  .bcc-body {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 242px;
    height: clamp(330px, 54vh, 525px);
    margin: 0 22px;
    border: 1px solid var(--edge);
    border-radius: 8px;
    overflow: hidden;
  }
  .bcc-results, aside { display: flex; flex-direction: column; min-height: 0; }
  .bcc-table, .bcc-list { overflow: auto; flex: 1; }
  table { border-collapse: separate; border-spacing: 0; text-align: left; width: 100%; }
  th, td { border-bottom: 1px solid var(--edge); padding: 0 10px; white-space: nowrap; }
  th { background: #f3f6f9; height: 39px; font-size: 13px; position: sticky; top: 0; }
  &.theme--dark th { background: #313843; }
  td { height: 43px; }
  td:first-child, th:first-child { padding-left: 16px; width: 40px; }
  input[type=checkbox] {
    appearance: auto; cursor: pointer; accent-color: #176aca;
    width: 16px; height: 16px; vertical-align: middle;
  }
  .bcc-name { font-weight: 500; }
  .bcc-source { display: none; }
  tbody tr:not(.disabled) { cursor: pointer; }
  tbody tr:hover, aside { background: var(--soft); }
  tbody tr.chosen { background: var(--accent); }
  tr.disabled td { opacity: .6; }
  .bcc-state { font-size: 13px; }
  .bcc-state::before {
    content: ''; display: inline-block; height: 7px; width: 7px; border-radius: 50%;
    background: #8796a8; margin-right: 6px; vertical-align: middle;
  }
  .bcc-state.live::before { background: #0eaf82; }
  .bcc-empty { text-align: center; padding: 60px 12px; }
  .bcc-pages { font-size: 13px; border-top: 1px solid var(--edge); padding: 7px 14px; gap: 10px; }
  aside { border-left: 1px solid var(--edge); padding: 12px; }
  .bcc-picked {
    justify-content: space-between; padding: 9px; margin-bottom: 8px;
    border: 1px solid var(--edge); background: var(--v-background-base, rgba(255,255,255,.04));
    border-radius: 6px; overflow-wrap: anywhere;
  }
  .bcc-foot { padding: 18px 22px; }
  @media (max-width: 640px) {
    td:nth-child(4), th:nth-child(4), td:nth-child(5), th:nth-child(5) { display: none; }
    .bcc-source { display: block; font-weight: 400; }
    td.bcc-name { white-space: normal; overflow-wrap: anywhere; max-width: 130px; }
    .bcc-state { font-size: 12px; }
    .bcc-state::before { margin-right: 3px; }
    .bcc-head .text-caption span { display: none; }
  }
  @media (max-width: 900px) {
    .bcc-head, .bcc-foot, .bcc-tools, .bcc-entry { padding: 12px; }
    .bcc-head .v-avatar, .bcc-foot span.text-caption { display: none; }
    .bcc-notice, .bcc-body { margin: 0 12px; }
    .bcc-tools { grid-template-columns: minmax(0,1fr) minmax(0,1fr); }
    .bcc-tools > :first-child { grid-column: 1 / -1; }
    .bcc-tools > :last-child { grid-column: 1 / -1; }
    .bcc-body { grid-template-columns: minmax(0,1fr); height: auto; overflow: visible; }
    .bcc-results { height: 350px; }
    aside { border-top: 1px solid var(--edge); border-left: 0; max-height: 210px; }
    th, td { padding: 0 5px; font-size: 12px; }
    td:first-child, th:first-child { padding-left: 7px; }
    .bcc-ip { font-size: 12px; }
    .bcc-foot { position: sticky; bottom: 0; background: inherit; }
  }
}
</style>
