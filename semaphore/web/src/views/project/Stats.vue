<template xmlns:v-slot="http://www.w3.org/1999/XSL/Transform">
  <div class="ops-page ops-list">
    <OpsPageHeader icon="mdi-view-dashboard-outline" :title="$t('dashboard')" />

    <DashboardMenu
      :project-id="projectId"
      :project-type="projectType"
      :can-update-project="can(USER_PERMISSIONS.updateProject)"
      :can-read="can(USER_PERMISSIONS.readProject)"
    />

    <TaskStats class="mt-4" :project-id="projectId" :can-read="can(USER_PERMISSIONS.readProject)" />

  </div>
</template>
<script>
import OpsPageHeader from '@/components/OpsPageHeader.vue';
import DashboardMenu from '@/components/DashboardMenu.vue';
import {
  TEMPLATE_TYPE_ACTION_TITLES,
  TEMPLATE_TYPE_ICONS,
  TEMPLATE_TYPE_TITLES,
  USER_PERMISSIONS,
} from '@/lib/constants';
import TaskStats from '@/components/TaskStats.vue';
import PermissionsCheck from '@/components/PermissionsCheck';

export default {
  computed: {
    USER_PERMISSIONS() {
      return USER_PERMISSIONS;
    },
  },

  components: { OpsPageHeader, TaskStats, DashboardMenu },

  mixins: [PermissionsCheck],

  props: {
    projectId: Number,
    projectType: String,
    userId: Number,
    user: Object,
  },

  data() {
    return {
      dateRanges: [{
        text: 'Past week',
        value: 'last_week',
      }, {
        text: 'Past month',
        value: 'last_month',
      }, {
        text: 'Past year',
        value: 'last_year',
      }],
      users: [{
        text: 'All users',
        value: null,
      }],

      TEMPLATE_TYPE_ICONS,
      TEMPLATE_TYPE_TITLES,
      TEMPLATE_TYPE_ACTION_TITLES,
      stats: null,
      dateRange: 'last_week',
    };
  },

  methods: {
  },
};
</script>
