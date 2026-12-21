<template>
  <v-dialog v-model="open" max-width="890" scrollable :persistent="saving">
    <template #activator="{ on, attrs }">
      <v-btn outlined color="primary" v-bind="attrs" v-on="on" data-testid="cloud-accounts">
        <v-icon left small>mdi-cloud-outline</v-icon>{{ t('directory') }}
      </v-btn>
    </template>
    <v-card class="cloud-directory">
      <v-card-title>
        {{ t('directory') }}<v-spacer />
        <v-btn icon :disabled="saving" @click="open = false" :aria-label="$t('assets.close')">
          <v-icon>mdi-close</v-icon>
        </v-btn>
      </v-card-title>
      <v-card-text>
        <p>{{ t('directoryHelp') }}</p>
        <v-progress-linear v-if="loading" indeterminate />
        <v-alert v-if="error" dense outlined type="error">
          {{ t(error) }}
          <v-btn small text @click="load">{{ $t('assets.retry') }}</v-btn>
        </v-alert>
        <template v-if="directory">
          <v-form ref="form" @submit.prevent="apply" class="edit-account">
            <v-autocomplete dense outlined hide-details v-model="draft.key_id" :items="keys"
              item-text="name" item-value="id" :label="t('credential')" :rules="[required]"
              @change="fill" />
            <v-text-field dense outlined hide-details v-model.trim="draft.name" maxlength="40"
              :label="t('account')" :rules="[required]" />
            <v-combobox dense outlined hide-details v-model="draft.region" :label="t('region')"
              :items="['bj', 'gz', 'su', 'sh', 'cd', 'wh', 'bd', 'hkg']"
              :rules="[v => /^[a-z][a-z0-9-]{0,19}$/.test(v || '')]" />
            <v-btn depressed color="primary" type="submit" :loading="saving">
              {{ editing ? t('saveAccount') : t('addAccount') }}
            </v-btn>
            <v-btn icon v-if="editing" @click="reset" :aria-label="$t('assets.close')">
              <v-icon>mdi-close</v-icon>
            </v-btn>
          </v-form>
          <div class="summary">
            <strong>{{ t('sourceCount', { n: directory.accounts.length }) }}</strong>
            <v-spacer />
            <v-text-field dense hide-details outlined clearable prepend-inner-icon="mdi-magnify"
              v-model="search" :placeholder="t('searchAccounts')" style="max-width: 290px" />
          </div>
          <v-simple-table>
            <thead>
              <tr>
                <th>{{ t('account') }}</th><th>{{ t('region') }}</th>
                <th>{{ t('credential') }}</th><th>{{ t('mode') }}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in rows" :key="id(a)">
                <td><strong>{{ a.name }}</strong></td>
                <td><code>{{ a.region }}</code></td>
                <td>{{ credential(a) }}</td>
                <td>{{ t(managed(a) ? 'central' : 'inline') }}</td>
                <td class="text-right">
                  <template v-if="managed(a)">
                    <v-btn icon small :disabled="saving" @click="edit(a)" :title="t('editAccount')">
                      <v-icon small>mdi-pencil-outline</v-icon>
                    </v-btn>
                    <v-btn icon small :disabled="saving || !!directory.used[id(a)]"
                      :title="t('remove')" @click="removing = a">
                      <v-icon small>mdi-delete-outline</v-icon>
                    </v-btn>
                  </template>
                  <v-btn v-else small text color="primary" @click="edit(a)">
                    {{ t('adopt') }}
                  </v-btn>
                </td>
              </tr>
            </tbody>
          </v-simple-table>
          <v-alert v-if="removing" dense text type="warning" class="mt-4">
            {{ t('removeAccount', { name: removing.name }) }}
            <v-btn small text @click="removing = null">{{ $t('assets.close') }}</v-btn>
            <v-btn small text color="error" @click="save(id(removing))" :loading="saving">
              {{ t('remove') }}
            </v-btn>
          </v-alert>
          <p class="mt-4">{{ t('legacyHelp') }}</p>
        </template>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<script>
import axios from 'axios';

export default {
  props: { projectId: Number },
  data() {
    return {
      open: false,
      saving: false,
      loading: false,
      error: '',
      search: '',
      directory: null,
      keys: [],
      editing: '',
      removing: null,
      draft: {},
    };
  },
  computed: {
    url() { return `/api/project/${this.projectId}`; },
    rows() {
      const q = (this.search || '').trim().toLowerCase();
      return this.directory.accounts.filter((a) => [a.name, a.region, this.credential(a)]
        .join(' ').toLowerCase().includes(q));
    },
  },
  watch: {
    open(v) { if (v) this.load(); },
  },
  methods: {
    t(key, params) { return this.$t(`bcc.${key}`, params); },
    id(a) { return `${a.key_id}/${a.region}`; },
    required(v) { return !!v; },
    managed(a) { return this.directory.managed.some((b) => this.id(b) === this.id(a)); },
    credential(a) { return this.keys.find((k) => k.id === a.key_id)?.name || '—'; },
    fill() {
      if (!this.draft.name) this.$set(this.draft, 'name', this.credential(this.draft).slice(0, 40));
    },
    reset() {
      this.editing = '';
      this.removing = null;
      this.draft = { region: 'bj' };
      this.$refs.form?.resetValidation();
    },
    async load() {
      this.error = '';
      this.directory = null;
      this.loading = true;
      this.reset();
      try {
        const [directory, keys] = await Promise.all([
          axios.get(`${this.url}/cloud-accounts`), axios.get(`${this.url}/keys`),
        ]);
        this.directory = directory.data;
        this.keys = (keys.data || []).filter(
          (k) => k.type === 'login_password' && !k.source_storage_type,
        );
      } catch {
        this.error = 'loadError';
      } finally {
        this.loading = false;
      }
    },
    edit(a) {
      this.reset();
      this.editing = this.id(a);
      this.draft = { ...a };
      this.$refs.form.$el.scrollIntoView({ block: 'center' });
    },
    apply() {
      if (this.$refs.form.validate()) this.save(this.editing, this.draft);
    },
    async save(id, account) {
      if (this.saving) return;
      this.saving = true;
      const managed = this.directory.managed.filter((a) => this.id(a) !== id);
      if (account) managed.push(account);
      try {
        await axios.put(`${this.url}/cloud-accounts`, {
          revision: this.directory.revision, managed,
        });
        this.$emit('changed');
        await this.load();
      } catch (e) {
        this.error = e.response?.status === 409 ? 'directoryChanged' : 'saveError';
      } finally {
        this.saving = false;
      }
    },
  },
};
</script>

<style scoped>
.edit-account, .summary { display:flex; gap:12px; align-items:center; }
.edit-account { background:var(--ops-canvas); padding:18px; border-radius:10px; }
.edit-account > div { flex: 2; min-width:0; }
.edit-account > div:nth-child(3) { flex:1; }
.summary { margin:22px 0 8px; }
</style>
