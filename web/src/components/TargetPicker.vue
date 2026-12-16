<template>
  <div>
    <v-select
      ref="account"
      :label="variable.title + ' *'"
      :items="variable.values"
      item-text="name"
      item-value="value"
      :value="group"
      :rules="[() => !!value || $t('targetRequired')]"
      outlined dense
      @change="open"
    >
      <template v-slot:append-outer v-if="group">
        <v-btn text small color="primary" @click="open(group)">{{ $t('pickHosts') }}</v-btn>
      </template>
    </v-select>
    <div v-if="value" class="mb-4 text-body-2 text-break">
      {{ $t('selectedHosts') }} ({{ chosen.length }}) · {{ chosen.join(', ') }}
    </div>
    <v-dialog v-model="visible" max-width="980" scrollable>
      <v-card>
        <v-card-title class="text-break">{{ $t('pickHosts') }} · {{ group }}</v-card-title>
        <v-card-text>
          <v-alert v-if="failed" type="error" text>
            {{ $t('targetsUnavailable') }}
            <v-btn text @click="open(group)">{{ $t('audit_retry') }}</v-btn>
          </v-alert>
          <template v-else>
            <v-row dense class="pt-2">
              <v-col cols="12" sm="6">
                <v-text-field v-model="query" outlined dense clearable hide-details
                  prepend-inner-icon="mdi-magnify" :label="$t('hostOrIp')" />
              </v-col>
              <v-col cols="6" sm="3">
                <v-autocomplete v-model="vpc" :items="vpcs" label="VPC"
                  outlined dense clearable hide-details />
              </v-col>
              <v-col cols="6" sm="3">
                <v-autocomplete v-model="tag" :items="tags" label="Tag"
                  outlined dense clearable hide-details />
              </v-col>
            </v-row>
            <v-data-table v-model="draft" item-key="id" show-select
              :items="filtered" :headers="headers" :loading="loading"
              :no-data-text="$t('noMatchingHosts')" :page.sync="page"
              :footer-props="{ 'items-per-page-options': [10, 25, 50] }">
              <template v-slot:item.data-table-select="{ item, isSelected, select }">
                <v-checkbox
                  :input-value="isSelected"
                  :aria-label="item.id"
                  @change="select"
                  dense hide-details class="ma-0 pa-0"
                />
              </template>
              <template v-slot:item.name="{ item }">
                {{ item.name || item.id }}
                <div v-if="item.name && item.name !== item.id" class="text-caption">
                  {{ item.id }}
                </div>
              </template>
              <template v-slot:item.tags="{ item }">{{ item.tags.join(', ') }}</template>
            </v-data-table>
          </template>
        </v-card-text>
        <v-divider />
        <v-card-actions class="pa-4 flex-wrap">
          <span aria-live="polite">
            {{ $t('selectedHosts') }} {{ draft.length }} / {{ hosts.length }}
          </span>
          <v-spacer />
          <v-btn text @click="visible = false">{{ $t('cancel') }}</v-btn>
          <v-btn color="primary" :disabled="loading || failed || !draft.length"
            @click="apply">{{ $t('applyHosts') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<script>
import axios from 'axios';

export default {
  props: {
    variable: Object,
    projectId: [Number, String],
    templateId: Number,
    inventoryId: Number,
    value: String,
  },
  data() {
    return {
      group: null,
      visible: false,
      loading: false,
      failed: false,
      query: '',
      vpc: null,
      tag: null,
      hosts: [],
      draft: [],
      page: 1,
      request: 0,
    };
  },
  computed: {
    chosen() {
      return this.value ? this.value.split(',') : [];
    },
    headers() {
      return [
        { text: this.$t('targetHostname'), value: 'name' },
        { text: 'IP', value: 'ip' },
        { text: 'VPC', value: 'vpc' },
        { text: 'Tag', value: 'tags', sortable: false },
      ];
    },
    vpcs() {
      return [...new Set(this.hosts.map((h) => h.vpc).filter(Boolean))].sort();
    },
    tags() {
      return [...new Set(this.hosts.flatMap((h) => h.tags))].sort();
    },
    filtered() {
      const q = (this.query || '').trim().toLowerCase();
      return this.hosts.filter((h) => (!this.vpc || h.vpc === this.vpc)
        && (!this.tag || h.tags.includes(this.tag))
        && [h.name, h.id, h.ip].some((s) => s.toLowerCase().includes(q)));
    },
  },
  watch: {
    value() {
      this.$refs.account.validate();
    },
    inventoryId() {
      this.visible = false;
      this.group = null;
      this.$emit('input', null);
    },
    filtered() {
      this.page = 1;
    },
  },
  methods: {
    async open(group) {
      const request = this.request + 1;
      this.request = request;
      const previous = new Set(this.group === group ? this.chosen : []);
      if (this.group !== group) this.$emit('input', null);
      this.group = group;
      this.visible = true;
      this.failed = false;
      this.loading = true;
      this.hosts = [];
      this.draft = [];
      this.query = '';
      this.vpc = null;
      this.tag = null;
      try {
        const { data } = await axios.get(
          `/api/project/${this.projectId}/templates/${this.templateId}/targets`,
          { params: { group }, timeout: 50000 },
        );
        if (request !== this.request) return;
        this.hosts = data;
        this.draft = data.filter((h) => previous.has(h.id));
      } catch {
        if (request === this.request) this.failed = true;
      } finally {
        if (request === this.request) this.loading = false;
      }
    },
    apply() {
      this.$emit('input', this.draft.map((h) => h.id).join(','));
      this.visible = false;
    },
  },
};
</script>
