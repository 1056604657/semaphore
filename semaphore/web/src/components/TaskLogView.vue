<template>
  <div
    class="task-log-view"
    :class="{'task-log-view--with-message': item.message || item.commit_message}"
  >
    <div class="px-5 task-log-view__message">
      <span
        v-if="item.message"
        class="mr-3"
      >
        <v-icon small>mdi-message-outline</v-icon>
        {{ item.message }}
      </span>

      <span
        class="d-inline-block"
        v-if="item.commit_message"
      >
        <v-icon small>mdi-source-fork</v-icon>
        {{ item.commit_message }}
      </span>
    </div>

    <div
      class="overflow-auto text-no-wrap px-5 task-log-view__status"
    >
      <TaskStatus :status="item.status" data-testid="task-status" />

      <span class="ml-3 hidden-xs-only task-log-view__status_part">

        <span v-if="user">{{ $t('ops.operator') }} <b>{{ user.name }}</b></span>
        <span v-if="item.start">
          · {{ $t('ops.started') }} <b>{{ item.start | formatDate }}</b></span>
      </span>

      <span class="ml-3 hidden-sm-and-down task-log-view__status_part">
        <v-icon
          small style="transform: translateY(-1px)">mdi-clock-outline</v-icon>
        {{ [item.start, item.end] | formatMilliseconds }}
      </span>
    </div>

    <v-tabs class="task-log-view__tabs" right v-model="tab">
      <v-tab>{{ $t('batch.log') }}</v-tab>
      <v-tab>{{ $t('batch.details') }}</v-tab>
      <v-tab
        v-if="isPro"
        :disabled="!isTaskStopped"
      >
        Summary
      </v-tab>
    </v-tabs>

    <div v-if="tab === 0" :class="{ 'log-filtered': isTaskStopped || script }">
      <div class="log-tools" v-if="isTaskStopped || script">
        <v-btn v-if="script" color="primary" small depressed target="_blank"
          :to="{ path: '/project/' + projectId + '/scripts', query: { run: itemId } }">
          {{ $t('batch.results') }}
        </v-btn>
        <template v-else>
          <v-btn small text color="primary" v-if="hosts.length" @click="summary = true">
            <v-icon small left>mdi-server-network</v-icon>
            {{ $t('batch.hosts') }} · {{ hosts.length }}
          </v-btn>
          <input type="search" v-model="search" :placeholder="$t('batch.find')"
            :aria-label="$t('batch.find')" />
          <v-btn small depressed :color="issues ? 'error' : undefined" :aria-pressed="issues"
            @click="issues = !issues">{{ $t('batch.issues') }}</v-btn>
          <v-btn icon small v-if="compact.length < output.length" :disabled="!!search || issues"
            :aria-pressed="verbose" :title="$t('batch.setup')" :aria-label="$t('batch.setup')"
            :color="verbose ? 'primary' : undefined" @click="verbose = !verbose">
            <v-icon small>mdi-format-list-bulleted</v-icon>
          </v-btn>
          <small role="status">{{ visible.length }}/{{ output.length }}</small>
          <v-btn v-if="issues || search" small text @click="issues = false; search = ''">
            {{ $t('ops.clear') }}
          </v-btn>
        </template>
      </div>
      <v-dialog v-model="summary" max-width="790" scrollable>
        <v-card>
          <v-card-title>{{ $t('batch.hosts') }} · {{ hosts.length }}<v-spacer />
            <v-btn icon @click="summary = false" :aria-label="$t('cancel')">
              <v-icon>mdi-close</v-icon>
            </v-btn>
          </v-card-title>
          <v-card-text>
            <v-simple-table dense>
              <thead><tr>
                <th>{{ $t('bcc.hostname') }}</th>
                <th v-for="key in ['ok', 'changedHosts', 'failed', 'unreachable']" :key="key">
                  {{ $t('batch.' + key) }}</th>
              </tr></thead>
              <tbody><tr v-for="h in hosts" :key="h.name" :class="{ 'error--text': h.issue }">
                <td><v-btn small text color="primary" @click="focusHost(h.name)">{{ h.name }}
                </v-btn></td>
                <td>{{ h.ok }}</td><td>{{ h.changed }}</td>
                <td>{{ h.failed }}</td><td>{{ h.unreachable }}</td>
              </tr></tbody>
            </v-simple-table>
          </v-card-text>
        </v-card>
      </v-dialog>
      <VirtualList
        class="task-log-records"
        :data-key="'id'"
        :data-sources="visible"
        :data-component="itemComponent"
        :estimate-size="22"
        :keeps="100"
        ref="records"
      >
        <div class="task-log-records__record" v-for="record in visible" :key="record.id">
          <div class="task-log-records__time">
            {{ record.time | formatTime }}
          </div>
          <div class="task-log-records__output" v-html="$options.filters.formatLog(record.output)">
          </div>
        </div>
      </VirtualList>

      <v-btn
        color="success"
        class="task-log-action-button"
        style="right: 260px; width: 70px;"
        v-if="item.status === 'waiting_confirmation'"
        @click="confirmTask()"
      >
        <v-icon>mdi-check</v-icon>
      </v-btn>

      <v-btn
        color="warning"
        class="task-log-action-button"
        style="right: 180px; width: 70px;"
        v-if="item.status === 'waiting_confirmation'"
        @click="rejectTask()"
      >
        <v-icon>mdi-close</v-icon>
      </v-btn>

      <v-btn
        color="error"
        class="task-log-action-button"
        style="right: 20px; width: 150px;"
        v-if="canStop"
        @click="stopTask(item.status === 'stopping')"
      >
        {{ item.status === 'stopping' ? $t('forceStop') : $t('stop') }}
      </v-btn>

      <v-btn
        v-if="isTaskStopped"
        color="blue-grey"
        :href="rawLogURL"
        class="task-log-action-button"
        style="right: 20px; width: 150px;"
        target="_blank"
        data-testid="task-rawLog"
      >{{ $t('raw_log') }}
      </v-btn>
    </div>

    <div v-else-if="tab === 1">
      <v-divider style="margin-top: -1px;" />

      <v-container fluid class="py-0 px-5 overflow-auto pt-4">
        <TaskDetails
          :item="item"
          :user="user"
          :schedule="schedule"
          :integration="integration"
          :project-id="projectId"
        />
      </v-container>
    </div>

    <div v-else-if="tab === 2">
      <v-divider style="margin-top: -1px;" />

      <AnsibleStageView
        :features="systemInfo.features"
        :project-id="projectId"
        :task-id="itemId"
      />
    </div>

  </div>
</template>

<style lang="scss">

@import '~vuetify/src/styles/settings/_variables';

$card-title-height: 68px;

$task-log-message-offset: -18px;
$task-log-message-height: 40px;
$task-log-message-height-total: $task-log-message-height + $task-log-message-offset;

$task-log-status-height: 32px;
$task-log-status-offset: -40px;
$task-log-tabs-height: 48px;

$task-log-status-tab-height:
  $task-log-tabs-height +
  $task-log-status-offset +
  $task-log-status-height;

.task-log-view__message {
  display: none;
  margin-top: $task-log-message-offset;
  height: $task-log-message-height;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.task-log-view__status {
  height: $task-log-status-height;
  margin-bottom: $task-log-status-offset;
}

.task-log-view__status_part {
  padding: 6px 10px;
  border-radius: 6px;
  background-color: var(--highlighted-card-bg-color);
}

.task-log-view__tabs {
  height: $task-log-tabs-height;
}

.task-log-action-button {
  position: absolute;
  bottom: 10px;
}

.task-log-records {
  background: black;
  color: white;
  height: calc(90dvh - #{$card-title-height + $task-log-status-tab-height});
  overflow: auto;
  font-family: monospace;
  margin: 0;
  padding: 5px 10px 50px;
}

.task-log-view--with-message .task-log-view__message {
  display: block;
}

.task-log-view--with-message .task-log-records {
  height: calc(90dvh -
    #{$card-title-height + $task-log-message-height-total + $task-log-status-tab-height});
}

.v-dialog--fullscreen {

  .task-log-records {
    height: calc(100dvh - #{$card-title-height + $task-log-status-tab-height});
  }

  .task-log-view--with-message .task-log-records {
    height: calc(100dvh -
      #{$card-title-height + $task-log-message-height-total + $task-log-status-tab-height});
  }
}

.log-tools {
  display: flex; height: 48px; padding: 6px 12px; gap: 8px; align-items: center;
  input {
    min-width: 40px; flex: 1; padding: 5px 10px; border-radius: 6px;
    color: inherit; border: 1px solid #8494ab70; font-size: 14px;
  }
  .v-btn { text-transform: none; letter-spacing: 0; }
  @media (max-width: 500px) {
    small, .v-btn:not(.v-btn--icon) .v-icon { display: none; }
    .v-btn { padding: 0 6px !important; min-width: 0 !important; }
  }
}
.log-filtered .task-log-records {
  max-height: calc(90dvh - 174px);
  background: #111d2e;
  line-height: 1.65;
  .task-log-records__time { color: #8ea3be; min-width: 82px; width: 82px; font-size: 12px; }
  .task-log-records__output { min-width: 0; overflow-wrap: anywhere; }
}
.v-dialog--fullscreen .log-filtered .task-log-records { max-height: calc(100dvh - 174px); }

.task-log-records__record {
  display: flex;
  flex-direction: row;
  justify-content: left;
}

.task-log-records__time {
  width: 120px;
  min-width: 120px;
  user-select: none;
  -webkit-user-select: none;
}

.task-log-records__output {
  width: 100%;
  white-space: pre-wrap;
}

</style>
<script>
import axios from 'axios';
import { recap, logMatches, withoutSetupNoise } from '@/lib/runLog';
import TaskStatus from '@/components/TaskStatus.vue';
import socket from '@/socket';
import VirtualList from 'vue-virtual-scroll-list';
import TaskLogViewRecord from '@/components/TaskLogViewRecord.vue';
import ProjectMixin from '@/components/ProjectMixin';
import AnsibleStageView from '@/components/AnsibleStageView.vue';
import TaskDetails from '@/components/TaskDetails.vue';

export default {
  components: {
    TaskDetails, AnsibleStageView, TaskStatus, VirtualList,
  },

  mixins: [ProjectMixin],

  props: {
    item: Object,
    projectId: Number,
    systemInfo: Object,
    features: null,
    canRead: Boolean,
  },

  data() {
    return {
      tab: 0,
      issues: false,
      verbose: false,
      search: '',
      summary: false,
      itemComponent: TaskLogViewRecord,
      output: [],
      outputBuffer: [],
      user: {},
      // The schedule or integration that started this task, resolved by id so
      // the details panel can name and link it. Null when the task was started
      // by a person, or when the origin has since been deleted.
      schedule: null,
      integration: null,
      autoScroll: true,
      // stages: null,
    };
  },

  watch: {
    async itemId() {
      this.reset();
      await this.loadData();
    },

    async projectId() {
      this.reset();
      await this.loadData();
    },

    // async tab() {
    //   if (this.tab === 1) {
    //     this.stages = await this.loadProjectEndpoint(`/tasks/${this.itemId}/stages`);
    //   }
    // },
  },

  computed: {
    script() { return !!this.item?.params?.script_sha256; },
    hosts() { return this.isTaskStopped && !this.script ? recap(this.output) : []; },
    compact() {
      return this.hosts.length ? withoutSetupNoise(this.output) : this.output;
    },
    visible() {
      if (this.issues || this.search) return logMatches(this.output, this.search, this.issues);
      return this.verbose ? this.output : this.compact;
    },
    itemId() {
      return this.item?.id;
    },

    isTaskStopped() {
      return [
        'stopped',
        'error',
        'success',
        'canceled',
        'rejected',
      ].includes(this.item.status);
    },

    rawLogURL() {
      return `${this.systemInfo?.web_host || ''}/api/project/${this.projectId}/tasks/${this.itemId}/raw_output`;
    },

    canStop() {
      return [
        'running',
        'stopping',
        'waiting',
        'starting',
        'waiting_confirmation',
        'confirmed',
        'rejected',
      ].includes(this.item.status);
    },

    isPro() {
      return (process.env.VUE_APP_BUILD_TYPE || '').startsWith('pro_');
    },
  },

  async created() {
    this.outputInterval = setInterval(() => {
      this.$nextTick(() => {
        const len = this.outputBuffer.length;
        if (len === 0) {
          return;
        }

        const scrollContainer = this.$refs.records?.$el;
        if (!scrollContainer) {
          return;
        }

        // Check if the current position is already at the bottom
        const currentScrollTop = scrollContainer.scrollTop;
        const maxScrollTop = scrollContainer.scrollHeight - scrollContainer.clientHeight;

        // Add a new item to the list
        this.output.push(...this.outputBuffer.splice(0, len));

        // If the user is already at the bottom, keep it scrolled to the bottom
        // Otherwise, maintain the current scroll position
        this.$nextTick(() => {
          if (Math.abs(currentScrollTop - maxScrollTop) <= 1) {
            // User is at the bottom, scroll to the bottom
            scrollContainer.scrollTop = scrollContainer.scrollHeight;
          } else {
            // User is not at the bottom, preserve current scroll position
            scrollContainer.scrollTop = currentScrollTop;
          }
        });
      });
    }, 1000);
    this.socketListenerId = socket.addListener((data) => this.onWebsocketDataReceived(data));
    await this.loadData();
  },

  beforeDestroy() {
    clearInterval(this.outputInterval);
    socket.removeListener(this.socketListenerId);
  },

  methods: {
    async confirmTask() {
      await axios({
        method: 'post',
        url: `/api/project/${this.projectId}/tasks/${this.itemId}/confirm`,
        responseType: 'json',
        data: {},
      });
    },

    async rejectTask() {
      await axios({
        method: 'post',
        url: `/api/project/${this.projectId}/tasks/${this.itemId}/reject`,
        responseType: 'json',
        data: {},
      });
    },

    async stopTask(force) {
      await axios({
        method: 'post',
        url: `/api/project/${this.projectId}/tasks/${this.itemId}/stop`,
        responseType: 'json',
        data: {
          force,
        },
      });
    },

    focusHost(host) {
      this.issues = false;
      this.search = host;
      this.summary = false;
    },
    reset() {
      this.verbose = false;
      this.search = '';
      this.issues = false;
      this.summary = false;
      this.output = [];
      this.outputBuffer = [];

      this.user = {};
      this.schedule = null;
      this.integration = null;
    },

    onWebsocketDataReceived(data) {
      if (data.project_id !== this.projectId || data.task_id !== this.itemId) {
        return;
      }

      switch (data.type) {
        case 'update':
          Object.assign(this.item, {
            ...data,
            type: undefined,
          });
          break;
        case 'log':
          this.outputBuffer.push({
            ...data,
            id: data.time + data.output,
          });
          break;
        default:
          break;
      }
    },

    // Only a 404 proves the origin is gone. A timeout or a 500 means we simply
    // do not know, and must not be reported to the user as "deleted".
    async loadOrigin(url) {
      try {
        return { status: 'ready', data: (await axios({ method: 'get', url, responseType: 'json' })).data };
      } catch (e) {
        return { status: e.response && e.response.status === 404 ? 'missing' : 'error', data: null };
      }
    },

    async loadData() {
      // Distinguishes "still loading" from "not there", so a valid origin is
      // never briefly labelled as deleted.
      if (this.item.schedule_id && this.canRead) {
        this.schedule = { status: 'loading', data: null };
      }
      if (this.item.integration_id && this.canRead) {
        this.integration = { status: 'loading', data: null };
      }

      // These requests are fired again on every task change; without this the
      // slower response of an earlier task can land after a later one.
      const requested = { project: this.projectId, task: this.itemId };

      const [output, user, schedule, integration] = await Promise.all([

        (await axios({
          method: 'get',
          url: `/api/project/${this.projectId}/tasks/${this.itemId}/output`,
          responseType: 'json',
        })).data.map((item) => ({
          ...item,
          id: item.time + item.output,
        })),

        this.item.user_id ? (await axios({
          method: 'get',
          url: `/api/users/${this.item.user_id}`,
          responseType: 'json',
        })).data : null,

        this.item.schedule_id && this.canRead
          ? this.loadOrigin(`/api/project/${this.projectId}/schedules/${this.item.schedule_id}`)
          : null,

        this.item.integration_id && this.canRead
          ? this.loadOrigin(`/api/project/${this.projectId}/integrations/${this.item.integration_id}`)
          : null,
      ]);

      if (requested.project !== this.projectId || requested.task !== this.itemId) {
        return;
      }

      this.output = output;
      this.user = user;
      this.schedule = schedule;
      this.integration = integration;
    },
  },
};
</script>
