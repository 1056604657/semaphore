<template xmlns:v-slot="http://www.w3.org/1999/XSL/Transform">
  <div v-if="items != null" class="ops-page">
    <EditDialog
      v-model="editDialog"
      :save-button-text="itemId === 'new' ? $t('create') : $t('save')"
      :title="itemId === 'new' ? $t('newKey') : $t('credentialEdit')"
      :max-width="560"
      @save="loadItemsAndShowPublicKey($event)"
    >
      <template v-slot:form="{ onSave, onError, needSave, needReset }">
        <KeyForm
          :project-id="projectId"
          :item-id="itemId"
          @save="onSave"
          @error="onError"
          :need-save="needSave"
          :need-reset="needReset"
          :support-storages="features.secret_storages"
        />
      </template>
    </EditDialog>

    <EditDialog
      :max-width="700"
      v-model="createdPublicKeyDialog"
      :save-button-text="null"
      :title="$t('credentialPublicKey')"
      hide-buttons
    >
      <template v-slot:form="{}">
        <div class="mb-4">
          <div style="position: relative">
            <pre
              style="
                overflow: auto;
                background: gray;
                color: white;
                border-radius: 10px;
                margin-top: 5px;
                white-space: normal;
              "
              class="pa-2"
              >{{ createdPublicKey }}</pre
            >

            <CopyClipboardButton
              style="position: absolute; right: 0; top: 0"
              :text="createdPublicKey"
            />
          </div>
        </div>
      </template>
    </EditDialog>

    <ObjectRefsDialog
      object-title="access key"
      :object-refs="itemRefs"
      :project-id="projectId"
      v-model="itemRefsDialog"
    />

    <YesNoDialog
      :title="$t('deleteKey')"
      :text="$t('askDeleteKey')"
      v-model="deleteItemDialog"
      @yes="deleteItem(itemId)"
    />

    <OpsPageHeader icon="mdi-key-outline" :title="$t('keyStore')">
      <v-btn
        color="primary"
        @click="editItem('new')"
        v-if="can(USER_PERMISSIONS.manageProjectResources)"
      ><v-icon left>mdi-plus</v-icon>{{ $t('newKey') }}</v-btn>
    </OpsPageHeader>

    <KeyStoreMenu v-if="isPro" :project-id="projectId" />

    <main class="credentials">
      <div class="summary">
        <button
          v-for="stat in summary"
          :key="stat.value"
          class="metric"
          :class="{ selected: status === stat.value }"
          type="button"
          :aria-pressed="status === stat.value"
          @click="status = stat.value"
        >
          <v-icon :color="stat.color">{{ stat.icon }}</v-icon>
          <span>{{ stat.label }}</span>
          <strong>{{ stat.count }}</strong>
        </button>
      </div>
      <v-card outlined class="panel">
        <div class="filters">
          <v-text-field
            v-model="search" :placeholder="$t('credentialSearch')"
            :aria-label="$t('credentialSearch')" prepend-inner-icon="mdi-magnify"
            outlined dense hide-details clearable
          />
          <v-select
            v-model="keyType" :label="$t('credentialType')" :items="typeOptions"
            outlined dense hide-details clearable
          />
          <v-select
            v-model="status" :label="$t('credentialStatus')" :items="statusOptions"
            outlined dense hide-details
          />
          <v-btn icon :title="$t('credentialReset')" :aria-label="$t('credentialReset')"
            @click="resetFilters">
            <v-icon>mdi-filter-remove-outline</v-icon>
          </v-btn>
        </div>
        <v-data-table
          :headers="headers" :items="filteredKeys" :items-per-page="10"
          :footer-props="{
            'items-per-page-options': [10, 25, 50],
            'items-per-page-text': $t('rowsPerPage'),
          }"
          :no-data-text="items.length ? $t('credentialNoMatch') : $t('credentialEmpty')"
        >
          <template v-slot:item.name="{ item }">
            <div class="key-cell">
              <v-icon color="primary" size="21">{{ keyIcon(item) }}</v-icon>
              <div>
                <button type="button" class="key-name primary--text" @click="openDetails(item)">
                  {{ item.name }}
                </button>
                <v-chip v-if="item.empty && item.type !== 'none'" color="error" x-small>
                  {{ $t('empty') }}
                </v-chip>
                <v-chip v-if="item.synchronized" x-small>{{ $t('synchronized') }}</v-chip>
                <div class="text--secondary purpose" v-if="item.purpose" :title="item.purpose">
                  {{ item.purpose }}
                </div>
              </div>
            </div>
          </template>
          <template v-slot:item.type="{ item }">
            {{ typeLabel(item.type) }}
          </template>
          <template v-slot:item.custodian="{ item }">{{ item.custodian || '—' }}</template>
          <template v-slot:item.rotate_on="{ item }">
            <div class="rotation">
              <v-chip small label :color="statusColor(item)" outlined>
                {{ $t('rotation_' + stateOf(item)) }}
              </v-chip>
              <span class="text--secondary" v-if="item.rotate_on && item.type !== 'none'">
                {{ item.rotate_on }}
              </span>
            </div>
          </template>
          <template v-slot:item.actions="{ item }">
            <div class="d-flex" v-if="allowActions()">
              <v-btn icon small @click="editItem(item.id)" :title="$t('edit')"
                :aria-label="$t('edit') + ' ' + item.name">
                <v-icon small>mdi-pencil-outline</v-icon>
              </v-btn>
              <v-btn icon small @click="askDeleteItem(item.id)" :title="$t('deleteKey')"
                :aria-label="$t('deleteKey') + ' ' + item.name">
                <v-icon small>mdi-trash-can-outline</v-icon>
              </v-btn>
            </div>
          </template>
        </v-data-table>
      </v-card>
    </main>

    <v-dialog :value="!!selectedKey" @input="closeDetails" max-width="580" scrollable>
      <v-card v-if="selectedKey">
        <v-card-title class="flex-nowrap">
          <v-icon left color="primary">{{ keyIcon(selectedKey) }}</v-icon>
          <span class="text-truncate">{{ selectedKey.name }}</span>
          <v-spacer />
          <v-btn icon :aria-label="$t('close2')" @click="closeDetails">
            <v-icon>mdi-close</v-icon>
          </v-btn>
        </v-card-title>
        <v-divider />
        <v-card-text class="pt-5">
          <dl class="key-details">
            <dt>{{ $t('credentialType') }}</dt><dd>{{ typeLabel(selectedKey.type) }}</dd>
            <dt>{{ $t('credentialSource') }}</dt><dd>{{ sourceLabel }}</dd>
            <dt>{{ $t('credentialContact') }}</dt><dd>{{ selectedKey.custodian || '—' }}</dd>
            <dt>{{ $t('credentialPurpose') }}</dt><dd>{{ selectedKey.purpose || '—' }}</dd>
            <dt>{{ $t('rotationDate') }}</dt>
            <dd>
              {{ selectedKey.rotate_on || '' }}
              <span :class="statusColor(selectedKey) + '--text'">
                {{ $t('rotation_' + stateOf(selectedKey)) }}
              </span>
            </dd>
            <template v-if="selectedKey.rotate_on && selectedKey.type !== 'none'">
              <dt>{{ $t('reminderDays') }}</dt>
              <dd>{{ reminderDays(selectedKey) }}</dd>
            </template>
          </dl>
          <p class="mt-3 text-caption">{{ $t('credentialReminder') }}</p>
          <v-divider />
          <h3 class="my-4">{{ $t('credentialRefs') }}</h3>
          <v-progress-linear v-if="loadingRefs" indeterminate />
          <v-alert v-else-if="refsError" type="error" text>
            {{ $t('credentialRefsFailure') }}
          </v-alert>
          <ObjectRefsView v-else-if="hasRefs" hide-warning :object-refs="refs"
            :project-id="projectId" />
          <span v-else>{{ $t('credentialNoRefs') }}</span>
        </v-card-text>
        <v-card-actions v-if="allowActions()">
          <v-spacer />
          <v-btn color="primary" text @click="editItem(selectedKey.id); closeDetails()">
            {{ $t('credentialEdit') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>
<script>
import OpsPageHeader from '@/components/OpsPageHeader.vue';
import dayjs from 'dayjs';
import ObjectRefsView from '@/components/ObjectRefsView.vue';
import { matchesCredential, reminderDays, rotationStatus } from '@/lib/credentialRotation';
import ItemListPageBase from '@/components/ItemListPageBase';
import KeyForm from '@/components/KeyForm.vue';
import PageMixin from '@/components/PageMixin';
import KeyStoreMenu from '@/components/KeyStoreMenu.vue';
import CopyClipboardButton from '@/components/CopyClipboardButton.vue';

export default {
  components: {
    OpsPageHeader,
    ObjectRefsView,
    CopyClipboardButton,
    KeyStoreMenu,
    KeyForm,
  },

  mixins: [ItemListPageBase, PageMixin],

  props: {
    systemInfo: Object,
  },

  mounted() {
    this.calendarTimer = setInterval(() => {
      this.today = dayjs().format('YYYY-MM-DD');
    }, 60000);
  },

  beforeDestroy() {
    clearInterval(this.calendarTimer);
  },

  watch: {
    projectId() {
      this.closeDetails();
      this.resetFilters();
    },
  },

  computed: {
    typeOptions() {
      return ['ssh', 'login_password', 'string', 'none'].map((value) => ({
        value, text: this.typeLabel(value),
      }));
    },
    statusOptions() {
      return ['', 'overdue', 'dueSoon', 'scheduled', 'unscheduled', 'notApplicable']
        .map((value) => ({
          value, text: value ? this.$t(`rotation_${value}`) : this.$t('credentialAll'),
        }));
    },
    summary() {
      const metrics = [
        { value: '', icon: 'mdi-key-chain-variant', color: 'primary' },
        { value: 'overdue', icon: 'mdi-alert-circle-outline', color: 'error' },
        { value: 'dueSoon', icon: 'mdi-clock-outline', color: 'warning' },
        { value: 'unscheduled', icon: 'mdi-calendar-blank-outline', color: 'grey' },
      ];
      return metrics.map((metric) => ({
        ...metric,
        label: this.statusOptions.find((opt) => opt.value === metric.value).text,
        count: this.items
          .filter((key) => !metric.value || this.stateOf(key) === metric.value).length,
      }));
    },
    filteredKeys() {
      return this.items.filter((key) => (!this.keyType || this.keyType === key.type)
        && (!this.status || this.status === this.stateOf(key))
        && (!this.search || matchesCredential(key, this.search)));
    },
    sourceLabel() {
      const names = { env: 'credentialEnv', file: 'credentialFile' };
      const source = this.selectedKey.source_storage_type;
      return source === 'vault' ? 'Vault' : this.$t(names[source] || 'credentialLocal');
    },
    hasRefs() {
      return Object.values(this.refs).some((list) => list && list.length);
    },

    isPro() {
      return (process.env.VUE_APP_BUILD_TYPE || '').startsWith('pro_');
    },
  },

  data() {
    return {
      search: '',
      keyType: null,
      status: '',
      selectedKey: null,
      refs: {},
      refsError: false,
      loadingRefs: false,
      today: dayjs().format('YYYY-MM-DD'),
      createdPublicKeyDialog: false,
      createdPublicKey: '',
    };
  },

  methods: {
    reminderDays,
    resetFilters() {
      this.search = '';
      this.keyType = null;
      this.status = '';
    },
    stateOf(key) {
      return rotationStatus(key, this.today);
    },
    statusColor(key) {
      const colors = { overdue: 'error', dueSoon: 'warning', scheduled: 'success' };
      return colors[this.stateOf(key)] || 'grey';
    },
    keyIcon(key) {
      const icons = { ssh: 'mdi-key-outline', login_password: 'mdi-account-lock-outline', string: 'mdi-form-textbox-password' };
      return icons[key.type] || 'mdi-minus-circle-outline';
    },
    typeLabel(type) {
      const labels = {
        ssh: 'keyFormSshKey',
        login_password: 'keyFormLoginPassword',
        string: 'keyFormString',
        none: 'keyFormNone',
      };
      return labels[type] ? this.$t(labels[type]) : type;
    },
    closeDetails() {
      this.selectedKey = null;
    },
    async openDetails(key) {
      this.selectedKey = key;
      this.loadingRefs = true;
      this.refsError = false;
      this.refs = {};
      try {
        const refs = await this.loadProjectEndpoint(`/keys/${key.id}/refs`);
        if (this.selectedKey === key) this.refs = refs;
      } catch (e) {
        if (this.selectedKey === key) this.refsError = true;
      } finally {
        if (this.selectedKey === key) this.loadingRefs = false;
      }
    },

    async loadItemsAndShowPublicKey(e) {
      await this.loadItems();

      const generatedCreatePublicKey = e && e.action === 'new'
        ? this.extractPublicKey((e || {}).item)
        : '';
      const isGeneratedOnCreate = generatedCreatePublicKey !== '';
      const isGeneratedOnUpdate = e && e.action === 'edit' && e.item && e.item.generate_ssh_key;
      if (!isGeneratedOnCreate && !isGeneratedOnUpdate) {
        this.createdPublicKey = '';
        return;
      }

      const itemId = e && e.item ? e.item.id : null;
      const reloadedItem = itemId ? this.items.find((x) => x.id === itemId) : null;
      const publicKey = generatedCreatePublicKey
        || this.extractPublicKey(reloadedItem)
        || this.extractPublicKey((e || {}).item);

      if (!publicKey) {
        this.createdPublicKey = '';
        return;
      }

      this.createdPublicKey = publicKey;
      this.createdPublicKeyDialog = true;
    },

    extractPublicKey(item) {
      if (!item || !item.plain) {
        return '';
      }

      try {
        const plain = JSON.parse(item.plain);
        return plain.public_key || '';
      } catch (e) {
        return '';
      }
    },

    getHeaders() {
      return [
        { text: this.$t('name'), value: 'name' },
        { text: this.$t('credentialType'), value: 'type' },
        { text: this.$t('credentialContact'), value: 'custodian' },
        { text: this.$t('rotationDate'), value: 'rotate_on' },
        { value: 'actions', sortable: false, width: 90 },
      ];
    },
    getItemsUrl() {
      return `/api/project/${this.projectId}/keys`;
    },
    getSingleItemUrl() {
      return `/api/project/${this.projectId}/keys/${this.itemId}`;
    },
    getEventName() {
      return 'i-keys';
    },
  },
};
</script>

<style scoped>
.credentials .metric, .credentials .panel {
  background: var(--ops-surface);
  color: var(--ops-ink);
  border-color: var(--ops-edge);
}
.credentials .metric.selected {
  background: var(--ops-tint);
  border-color: var(--ops-accent);
  color: var(--ops-accent);
}
.summary, .filters {
  display: grid;
  gap: 16px;
  align-items: center;
}
.summary {
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin-bottom: 20px;
}
.metric, .panel {
  border: 1px solid rgba(120, 135, 150, .28);
  border-radius: 10px;
}
.metric {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 4px 12px;
  text-align: left;
  padding: 16px;
  align-items: center;
}
.metric .v-icon { grid-row: span 2; font-size: 26px; }
.metric span, .purpose, .rotation span { font-size: 13px; }
.metric strong { font-size: 26px; line-height: 1.2; font-variant-numeric: tabular-nums; }
.metric:hover, .metric.selected { border-color: var(--v-primary-base, #1976d2); }
.metric.selected { background: rgba(33, 130, 220, .07); }
.panel { overflow: hidden; }
.filters {
  grid-template-columns: minmax(220px, 1fr) 175px 175px auto;
  padding: 20px 16px;
}
.key-cell, .rotation {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 0;
}
.key-name, .key-details dd { overflow-wrap: anywhere; }
.key-name { font-weight: 600; text-align: left; }
.key-name:hover { text-decoration: underline; }
.purpose { max-width: 290px; white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.rotation { flex-wrap: wrap; gap: 6px; font-variant-numeric: tabular-nums; }
.key-details { display: grid; grid-template-columns: auto 1fr; gap: 12px 24px; }
.key-details dd { font-weight: 500; }
@media (max-width: 1060px) {
  .summary, .filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .filters > :first-child { grid-column: span 2; }
  .metric { padding: 10px; gap: 4px 8px; }
  .filters { gap: 12px; }
  .purpose { max-width: 180px; }
}
@media (max-width: 599px) {
  .filters { grid-template-columns: minmax(0, 1fr) 42px; padding: 14px 10px; }
  .filters > :nth-child(2) { grid-column: 1 / -1; }
  .filters .v-input { min-width: 0; }
  .credentials ::v-deep .v-data-table__wrapper > table,
  .credentials ::v-deep .v-data-table__wrapper :is(thead, tbody, tr, th) {
    display: block;
    width: 100% !important;
  }
  .credentials ::v-deep .v-data-table__wrapper .v-data-table__mobile-row {
    display: flex;
    width: 100%;
    flex-wrap: wrap;
    gap: 4px 12px;
    white-space: normal;
    padding: 6px 0;
    height: auto;
  }
  .credentials ::v-deep .v-data-table__mobile-row__cell {
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  .key-cell, .rotation { padding: 4px 0; }
  .credentials ::v-deep .v-data-footer { margin-inline: 0; justify-content: center; }
}
</style>
