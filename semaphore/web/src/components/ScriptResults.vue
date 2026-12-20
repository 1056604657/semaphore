<template>
  <div class="script-results">
    <header class="actions">
      <strong>#{{ result.id }} · {{ result.request.name }}</strong>
      <v-chip small :color="color" dark>{{ tr('state.' + result.status) }}</v-chip>
      <v-spacer />
      <v-btn text @click="show = !show">{{ tr('script') }}</v-btn>
      <v-btn v-if="!result.done" color="error" outlined
        @click="stop = true">{{ $t('stop') }}</v-btn>
      <template v-else>
        <v-btn outlined color="primary" @click="download">{{ tr('export') }}</v-btn>
        <v-btn v-if="failed.length" depressed color="primary" @click="$emit('select', failed)">
          {{ tr('retry') }} · {{ failed.length }}
        </v-btn>
      </template>
    </header>
    <small>ansible · {{ tr('concurrency') }} {{ result.request.concurrency }}
      · {{ result.request.timeout }}s · {{ tr('retention') }}</small>
    <details v-if="show" open>
      <summary>SHA-256 · {{ result.digest }}</summary>
      <pre class="preview">{{ result.request.body }}</pre>
    </details>
    <v-progress-linear class="mt-4" height="5" rounded :value="progress" />
    <v-alert v-if="result.done && entries.some(r => r.status === 'unknown')" class="mt-4"
      dense text type="warning">{{ tr('uncertain') }}</v-alert>
    <div class="counts">
      <button v-for="key in statuses" :key="key" @click="filter = key; index = null"
        :class="[key, { selected: filter === key }]">
        {{ tr(key) }} <strong>{{ entries.filter(h => key === 'all' || h.status === key).length }}
        </strong>
      </button>
    </div>
    <div class="inspector">
      <aside>
        <v-text-field dense outlined hide-details clearable v-model="search" :label="tr('search')"
          prepend-inner-icon="mdi-magnify" @input="index = null" />
        <v-switch dense hide-details v-model="group" :label="tr('group')" @change="index = null" />
        <div class="hosts">
          <button v-for="row in rows" :key="row.index" :class="{ selected: row === active }"
            @click="index = row.index">
            <i :class="row.status"></i>
            <span>{{ row.host.hostname }}<small>{{ row.host.ip }}</small></span>
            <v-spacer />
            <b v-if="group">× {{ row.members.length }}</b>
            <small>{{ tr(row.status) }}</small>
          </button>
        </div>
      </aside>
      <article v-if="active">
        <h3>{{ active.host.hostname }} · {{ active.host.ip }}</h3>
        <small>{{ active.host.account }} · {{ active.host.region }}
          <template v-if="active.finished">
            · {{ tr('code') }} {{ active.code == null ? '—' : active.code }}
            · {{ ((active.finished - active.started) / 1000).toFixed(2) }}s
            · {{ new Date(active.finished).toLocaleString() }}
          </template>
        </small>
        <details v-if="group && active.members.length > 1">
          <summary>{{ tr('members') }} · {{ active.members.length }}</summary>
          <div v-for="h in active.members" :key="h.id">{{ h.hostname }} · {{ h.ip }}</div>
        </details>
        <v-alert v-if="active.truncated" text type="warning">{{ tr('truncated') }}</v-alert>
        <div class="console">
          <pre>{{ active.stdout || tr(active.finished ? 'empty' : active.status) }}</pre>
          <pre class="err" v-if="active.stderr">{{ active.stderr }}</pre>
        </div>
      </article>
      <article v-else>{{ tr('nothing') }}</article>
    </div>
    <v-dialog v-model="stop" max-width="460">
      <v-card><v-card-text class="pt-5">{{ tr('stopWarn') }}</v-card-text>
        <v-card-actions><v-spacer /><v-btn text @click="stop = false">{{ $t('cancel') }}</v-btn>
          <v-btn color="error" @click="$emit('stop'); stop = false">{{ $t('stop') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>
<script>

export default {

  props: { result: Object },
  data() {
    return {
      show: false, filter: 'all', search: '', group: false, index: null, stop: false,
    };
  },
  computed: {
    color() {
      return ({ error: 'error', success: 'success', stopped: 'grey' })[this.result.status]
        || 'primary';
    },
    statuses() {
      return ['all', 'ok', 'failed', 'unreachable', this.result.done ? 'unknown' : 'pending'];
    },
    entries() {
      const out = new Map((this.result.outputs || []).map((r) => [r.index, r]));
      return this.result.request.targets.map((host, i) => ({
        host, index: i + 1, status: this.result.done ? 'unknown' : 'pending', ...out.get(i + 1),
      }));
    },
    progress() { return ((this.result.outputs || []).length * 100) / this.entries.length; },
    failed() {
      return this.entries.filter((r) => ['failed', 'unreachable'].includes(r.status))
        .map((r) => r.host);
    },
    rows() {
      const q = (this.search || '').trim().toLowerCase();
      const groups = new Map();
      this.entries.filter(({ host, status }) => (this.filter === 'all' || status === this.filter)
        && [host.hostname, host.ip, host.account].join(' ').toLowerCase().includes(q))
        .forEach((row) => {
          const key = this.group && row.finished && !row.truncated
            ? JSON.stringify([row.status, row.code, row.stdout, row.stderr]) : row.index;
          if (!groups.has(key)) groups.set(key, { ...row, members: [] });
          groups.get(key).members.push(row.host);
        });
      return [...groups.values()];
    },
    active() { return this.rows.find((h) => h.index === this.index) || this.rows[0]; },
  },
  watch: {
    'result.done': function onDone(done) {
      if (done && this.filter === 'pending') this.filter = 'unknown';
    },
  },
  methods: {
    tr(k) { return this.$t(`batch.${k}`); },
    download() {
      const { id, status, digest } = this.result;
      const data = JSON.stringify({
        id, status, digest, results: this.entries,
      }, null, 2);
      const link = document.createElement('a');
      link.href = URL.createObjectURL(new Blob([data], { type: 'application/json' }));
      link.download = `script-${id}.json`;
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 1000);
    },
  },
};
</script>
