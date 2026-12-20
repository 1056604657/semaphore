<template>
  <div class="ops-page batch-page">
    <OpsPageHeader icon="mdi-console-line" :title="tr('title')">
      <v-btn text :to="'/project/' + projectId + '/history'">
        <v-icon small left>mdi-history</v-icon>{{ tr('history') }}
      </v-btn>
    </OpsPageHeader>
    <main>
      <v-progress-linear indeterminate v-if="!scope" />
      <v-alert v-if="error" type="error" outlined>{{ tr(error) }}</v-alert>
      <v-alert v-if="scope && !scope.enabled" outlined type="info">{{ tr('locked') }}</v-alert>
      <template v-else-if="scope && !runId">
        <div class="batch-work">
          <v-card outlined class="workspace">
            <CloudTargets :key="projectId" :targets="form.targets" :project-id="projectId"
              :template-id="scope.template_id" @change="form.targets = $event"
              @mode="mode = $event" @demo="demo = $event" :disabled="sending" />
            <section class="compose">
              <v-text-field outlined dense hide-details maxlength="80" v-model.trim="form.name"
                :label="tr('name')" :placeholder="tr('example')" data-testid="script-name" />
              <div class="editor" :class="{ expanded }" @keydown.esc="expand(false)">
                <div class="bar">
                  <v-icon small dark>mdi-console</v-icon><strong>Bash</strong>
                  <v-spacer />
                  <span v-if="checked" :class="{ bad: checked === 'invalid' }">
                    {{ tr(checked) }}
                  </span>
                  <v-btn small text dark :disabled="!form.body.trim() || checking" @click="check">
                    {{ tr('check') }}
                  </v-btn>
                  <v-btn small icon dark @click="expand(!expanded)" :aria-label="tr('expand')">
                    <v-icon>{{ expanded ? 'mdi-fullscreen-exit' : 'mdi-fullscreen' }}</v-icon>
                  </v-btn>
                </div>
                <codemirror ref="code" v-model="form.body" :options="editor" />
              </div>
              <small>{{ tr('notice') }}</small>
              <div class="settings">
                <v-text-field outlined dense hide-details type="number" min="1" max="20"
                  :label="tr('concurrency')" v-model.number="form.concurrency" />
                <v-text-field outlined dense hide-details type="number" min="5" max="1800"
                  :label="tr('timeout')" v-model.number="form.timeout" />
                <v-select outlined dense hide-details v-model="form.continue_on_error"
                  :label="tr('policy')" :items="policies" />
              </div>
            </section>
          </v-card>
          <v-alert v-if="demo || invalid" text type="warning" class="mt-3">
            {{ tr(demo ? 'demo' : 'range') }}
          </v-alert>
          <footer class="actions">
            <span><v-icon small>mdi-account-lock-outline</v-icon>
              ansible · {{ tr('noRoot') }}</span>
            <v-spacer />
            <v-btn outlined color="primary" :disabled="!ready || form.targets.length < 2"
              @click="review(true)" data-testid="trial">{{ tr('trial') }}</v-btn>
            <v-btn depressed color="primary" :disabled="!ready" @click="review(false)"
              data-testid="review">{{ tr('review') }} · {{ form.targets.length }}</v-btn>
          </footer>
        </div>
        <v-dialog v-model="confirm" max-width="640" :persistent="sending">
          <v-card v-if="confirm">
            <v-card-title>{{ tr(trial ? 'trial' : 'review') }} · {{ form.name }}</v-card-title>
            <v-card-text>
              <v-alert dense text type="warning">{{ tr('real') }}</v-alert>
              <v-select v-if="trial" v-model="choice" outlined dense :label="tr('single')"
                :items="form.targets" :item-text="hostText" return-object />
              <div v-else class="batch-confirm-list">
                <div v-for="h in form.targets" :key="h.id">{{ hostText(h) }} · {{ h.account }}</div>
              </div>
              <pre class="batch-preview my-3">{{ form.body }}</pre>
              ansible · {{ tr('concurrency') }} {{ trial ? 1 : form.concurrency }}
              · {{ form.timeout }}s · {{ tr(form.continue_on_error ? 'continue' : 'halt') }}
            </v-card-text>
            <v-card-actions><v-spacer />
              <v-btn text :disabled="sending" @click="confirm = false">{{ $t('cancel') }}</v-btn>
              <v-btn color="primary" depressed :loading="sending" @click="submit"
                data-testid="submit-script">{{ tr('run') }} · {{ trial ? 1 : form.targets.length }}
              </v-btn>
            </v-card-actions>
          </v-card>
        </v-dialog>
      </template>
      <template v-else-if="scope">
        <v-btn text @click="edit([])"><v-icon left>mdi-arrow-left</v-icon>{{ tr('new') }}</v-btn>
        <v-btn v-if="remaining.length && result && result.id === trialId
          && result.status === 'success'" color="primary"
          depressed @click="edit(remaining)">{{ tr('remaining') }} · {{ remaining.length }}</v-btn>
        <ScriptResults v-if="result" :result="result" @select="edit" @stop="stop" />
        <v-progress-linear v-else-if="!error" indeterminate />
      </template>
    </main>
  </div>
</template>
<script>
import OpsPageHeader from '@/components/OpsPageHeader.vue';
import axios from 'axios';
import { codemirror } from 'vue-codemirror';
import 'codemirror/lib/codemirror.css';
import 'codemirror/mode/shell/shell';
import 'codemirror/theme/material-darker.css';
import 'codemirror/addon/search/search';
import 'codemirror/addon/search/searchcursor';
import 'codemirror/addon/dialog/dialog';
import 'codemirror/addon/dialog/dialog.css';
import CloudTargets from '@/components/CloudTargets.vue';
import ScriptResults from '@/components/ScriptResults.vue';

const empty = () => ({
  targets: [], body: '#!/bin/bash\n', name: '', timeout: 300, concurrency: 10, continue_on_error: false,
});
export default {
  components: {
    OpsPageHeader, CloudTargets, codemirror, ScriptResults,
  },
  props: { projectId: Number },
  data() {
    return {
      scope: null,
      mode: '',
      demo: false,
      form: empty(),
      expanded: false,
      checked: '',
      checking: false,
      confirm: false,
      sending: false,
      choice: null,
      trial: false,
      error: '',
      result: null,
      remaining: [],
      trialId: null,
      previousConcurrency: 10,
      sequence: 0,
      timer: null,
      editor: {
        mode: 'shell',
        theme: 'material-darker',
        lineNumbers: true,
        indentUnit: 2,
        lineWrapping: true,
        extraKeys: { 'Ctrl-F': 'find', 'Cmd-F': 'find' },
      },
    };
  },
  computed: {
    url() { return `/api/project/${this.projectId}/scripts`; },
    runId() { return this.$route.query.run; },
    policies() {
      return [{ value: false, text: this.tr('halt') }, { value: true, text: this.tr('continue') }];
    },
    invalid() {
      const { concurrency: c, timeout: t, targets } = this.form;
      return new Blob([this.form.name]).size > 128 || !Number.isInteger(c)
        || c < 1 || c > 20 || !Number.isInteger(t) || t < 5
        || t > 1800 || targets.length > 500 || new Blob([this.form.body]).size > 65536;
    },
    ready() {
      return !this.sending && !this.demo && !this.invalid && this.mode === 'cloud'
        && this.form.name && this.form.targets.length && this.form.body.trim()
        && this.checked !== 'invalid';
    },
  },
  watch: {
    'form.body': function resetCheck() { this.checked = ''; },
    projectId: { immediate: true, handler: 'init' },
    runId() { this.load(); },
  },
  beforeDestroy() { this.sequence += 1; clearTimeout(this.timer); },
  methods: {
    tr(k) { return this.$t(`batch.${k}`); },
    hostText(h) { return `${h.hostname} · ${h.ip}`; },
    async init() {
      const url = this.url;
      this.scope = null;
      this.sequence += 1;
      clearTimeout(this.timer);
      this.expanded = false;
      this.form = empty();
      this.form.targets = this.$route.params.targets || [];
      this.remaining = [];
      this.confirm = false;
      this.error = '';
      this.result = null;
      try {
        const { data } = await axios.get(url);
        if (url !== this.url) return;
        this.scope = data;
        this.load();
      } catch (e) { this.scope = {}; this.error = 'error'; }
    },
    expand(value) {
      this.expanded = value;
      this.$nextTick(() => this.$refs.code.codemirror.refresh());
    },
    async check() {
      const { body } = this.form;
      this.checking = true;
      try {
        const { data } = await axios.post(`${this.url}?check=1`, { body });
        if (body === this.form.body) this.checked = data.valid ? 'valid' : 'invalid';
      } catch (e) { this.error = 'error'; } finally { this.checking = false; }
    },
    review(trial) {
      this.error = '';
      this.trial = trial;
      [this.choice] = this.form.targets;
      this.confirm = true;
    },
    async submit() {
      if (this.sending || !this.ready) return;
      this.sending = true;
      const url = this.url;
      const request = { ...this.form, confirmed: true };
      if (this.trial) {
        request.targets = [this.choice];
        request.concurrency = 1;
      }
      try {
        const { data } = await axios.post(url, request);
        if (this.url !== url) return;
        this.trialId = this.trial ? data.id : null;
        this.previousConcurrency = this.form.concurrency;
        this.remaining = this.trial ? this.form.targets.filter((h) => h.ip !== this.choice.ip) : [];
        if (this.trial) this.form.targets = this.remaining;
        this.$router.push({ path: this.$route.path, query: { run: data.id } });
      } catch (e) {
        const status = e.response?.status;
        this.error = ({ 409: 'changed', 422: 'invalid', 403: 'locked' })[status] || 'submitError';
      } finally { this.confirm = false; this.sending = false; }
    },
    async stop() {
      try {
        await axios.post(`/api/project/${this.projectId}/tasks/${this.runId}/stop`, { force: false });
      } catch (e) { this.error = 'error'; }
    },
    edit(targets) {
      this.form = targets.length ? { ...this.result.request, targets, confirmed: false } : empty();
      if (targets === this.remaining) this.form.concurrency = this.previousConcurrency;
      this.remaining = [];
      this.$router.push({ path: this.$route.path });
    },
    load() {
      this.error = '';
      this.result = null;
      this.sequence += 1;
      clearTimeout(this.timer);
      if (!this.runId || !this.scope?.enabled) return;
      if (typeof this.runId !== 'string' || !/^[1-9]\d*$/.test(this.runId)) { this.error = 'unavailable'; return; }
      this.poll(this.sequence);
    },
    async poll(sequence) {
      try {
        const previous = this.result;
        const seen = (previous?.outputs || []).map((r) => r.index).join(',');
        const { data } = await axios.get(`${this.url}/${this.runId}`, {
          params: previous ? { seen } : {},
        });
        if (this.sequence !== sequence) return;
        // Older servers always return a complete response, including the request.
        this.result = data.request ? data : {
          ...previous,
          ...data,
          outputs: [...(previous.outputs || []), ...(data.outputs || [])],
        };
        this.error = '';
        if (!data.done) this.timer = setTimeout(() => this.poll(sequence), 2000);
      } catch (e) {
        if (this.sequence !== sequence) return;
        if ([401, 403, 404].includes(e.response?.status)) {
          this.result = null;
          this.error = 'unavailable';
          return;
        }
        this.error = 'error';
        this.timer = setTimeout(() => this.poll(sequence), 5000);
      }
    },
  },
};
</script>
<style lang="scss">
.batch-page {
  --edge: #dfe5ef; --quiet: #60718a; --shade: #eff4ff; --accent: #285ce6;
  .theme--dark & {
    --edge: #384357; --quiet: #acbcd2; --shade: #263c61; --accent: #9bbaff;
  }

  small { font-size: 13px; color: var(--quiet); }
  .v-btn { text-transform: none; letter-spacing: 0; border-radius: 8px; }
  .batch-work {
    box-shadow: none;
    margin: 0;
    overflow: visible;
    &:not(.v-dialog--fullscreen) { max-height: none; }
    .workspace { box-shadow: 0 4px 22px #142d5910 !important; }
    .compose input:focus-visible { outline: none; }
  }
  .batch-work > .workspace {
    display: grid; grid-template-columns: minmax(335px, 38%) minmax(0, 1fr);
    border-radius: 14px; border-color: var(--edge); max-height: none;
    .run-targets { padding: 22px; max-height: 630px; }
    .run-list-title { flex-wrap: wrap; }
    .run-review {
      td, th { padding: 0 7px; }
      td:first-child, th:first-child { padding-left: 10px; }
      td:nth-child(3), th:nth-child(3), td:nth-child(4), th:nth-child(4) { display: none; }
      td small { display: block; font-size: 11px; }
      td .run-host { font-size: 13px; }
    }
    .compose { min-width: 0; padding: 24px; border-left: 1px solid var(--edge); }
  }
  .editor {
    background: #122036; border-radius: 11px; margin: 16px 0 7px; overflow: hidden;
    color: #edf3ff;
    .bar {
      display: flex; align-items: center; gap: 8px; padding: 7px 12px; background: #1c2d48;
      span:not(.v-btn__content) { color: #79dabb; font-size: 12px; }
      span.bad { color: #ffa89c; }
    }
    .CodeMirror {
      height: clamp(250px, 38vh, 460px); font: 14px/1.75 Consolas, monospace;
      background: #122036;
    }
    .CodeMirror-gutters { background: #122036; border: none; padding: 0 9px; }
    .CodeMirror-lines { padding: 14px 0; }
    .CodeMirror-linenumber { color: #8494af; }
    &.expanded {
      position: fixed; inset: 0; z-index: 210; margin: 0; border-radius: 0;
      .CodeMirror { height: calc(100dvh - 44px); }
    }
  }
  .settings { display: grid; grid-template-columns: 1fr 1fr 1.65fr; gap: 12px; margin-top: 22px; }
  .actions { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; margin: 18px 0; }
  footer.actions span { font-size: 14px; }
  .script-results {
    .counts {
      display: flex; flex-wrap: wrap; margin: 14px 0; gap: 6px;
      button { padding: 8px 12px; font-size: 14px; border-radius: 8px; }
      strong { margin-left: 5px; }
    }
    button.selected { background: var(--shade); color: var(--accent); }
    .inspector {
      display: grid; grid-template-columns: minmax(290px, 29%) minmax(0, 1fr);
      border: 1px solid var(--edge); border-radius: 12px;
    }
    aside { padding: 16px; border-right: 1px solid var(--edge); }
    .hosts {
      max-height: 48vh; overflow: auto; margin-top: 10px;
      button {
        display: flex; width: 100%; text-align: left; align-items: center;
        gap: 9px; padding: 12px 8px; border-radius: 8px; font-size: 14px;
        &:hover { background: var(--shade); }
      }
      small { display: block; font-size: 12px; }
      i { width: 8px; height: 8px; border-radius: 50%; background: #92a1b7; flex: none; }
      .ok { background: #13a378; }
      .failed { background: #dc5056; }
      .unreachable { background: #e5a241; }
    }
    article { padding: 20px; min-width: 0; }
    .console { min-height: 32vh; max-height: 48vh; margin-top: 14px; }
    .err { color: #ff9e95; }
    details { margin-top: 12px; }
    summary { cursor: pointer; color: var(--accent); }
    pre, summary, span, h3, strong { overflow-wrap: anywhere; }
    pre { white-space: pre-wrap; }
  }
  @media (max-width: 1050px) {
    .batch-work > .workspace, .script-results .inspector {
      grid-template-columns: minmax(0, 1fr);
      .compose, aside { padding: 15px; border: none; border-top: 1px solid var(--edge); }
      .run-targets { max-height: 350px; padding: 15px; }
      .run-empty svg { max-height: 86px; }
      .hosts { max-height: 23vh; }
    }
    .settings { grid-template-columns: 1fr 1fr; }
    .settings .v-select { grid-column: 1 / -1; }
    footer.actions > span { width: 100%; }
    .bar { flex-wrap: wrap; }
    .editor .bar { gap: 2px; }
    .editor .bar > span { order: 2; width: 100%; }
    footer.actions .v-btn { flex: 1; }
    footer.actions .spacer { display: none; }
  }
}
.batch-page .console, .batch-page .preview, .v-dialog .batch-preview {
  background: #122036; color: #e9f1ff; overflow: auto; max-height: 28vh;
  padding: 16px; border-radius: 9px; font: 14px/1.65 Consolas, monospace;
}
.batch-confirm-list { max-height: 18vh; overflow: auto; }
</style>
