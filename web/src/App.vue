<template>
  <div class="topbar">
    <div class="brand"><span style="color:#047857">●</span> channelgo <small>协作总线操控台</small></div>
    <div style="display:flex; gap:10px; align-items:center; flex-wrap:wrap">
      <el-select v-model="project" size="small" style="width:240px" placeholder="请先选择项目" @change="chooseProject">
        <el-option v-for="p in projects" :key="p.folder" :label="p.name + ' (' + p.folder + ')'" :value="p.folder" />
      </el-select>
      <el-tag v-if="project" size="small">角色 {{ userRole }}</el-tag>
      <el-button size="small" @click="logout">退出</el-button>
    </div>
  </div>

  <div v-if="!project" class="gate">
    <Home :project="project" :role="userRole" :refresh-key="refreshKey" @enter="chooseProject" @manage="manageProject" />
  </div>

  <template v-else>
    <div class="cards">
      <div class="card" v-for="c in cards" :key="c.label">
        <div class="label">{{ c.label }}</div><div class="value">{{ c.value }}</div>
      </div>
    </div>

    <div class="layout">
      <div class="nav">
        <button v-for="t in tabs" :key="t.key" :class="{ active: tab === t.key }" @click="tab = t.key">{{ t.label }}</button>
      </div>
      <div class="panel">
        <div class="panel-head">
          <h2>{{ tabs.find((t) => t.key === tab)?.label }}<small class="panel-sub">{{ currentProjectLabel }}</small></h2>
          <el-button size="small" @click="load">刷新</el-button>
        </div>
        <component :is="views[tab]" :project="project" :role="userRole" :refresh-key="refreshKey"
          @enter="enterProject" @manage="manageProject" />
      </div>
    </div>
  </template>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { api, clearSession, query, role as savedRole } from './api.js';
import Home from './views/Home.vue';
import Logs from './views/Logs.vue';
import Rooms from './views/Rooms.vue';
import Events from './views/Events.vue';
import Access from './views/Access.vue';
import Projects from './views/Projects.vue';
import Memory from './views/Memory.vue';
import Audit from './views/Audit.vue';

const tabs = [
  { key: 'home', label: '项目概览' },
  { key: 'rooms', label: '房间' },
  { key: 'logs', label: '日志控制台' },
  { key: 'events', label: '会话与事件' },
  { key: 'access', label: '接入与通道' },
  { key: 'projects', label: '项目管理' },
  { key: 'memory', label: '公共记忆与裁决' },
  { key: 'audit', label: '审计与行动' },
];
const views = { home: Home, rooms: Rooms, logs: Logs, events: Events, access: Access, projects: Projects, memory: Memory, audit: Audit };
const tab = ref('home');
const project = ref(localStorage.getItem('channelgo_project') || '');
const projects = ref([]);
const summary = ref({});
const refreshKey = ref(0);
const userRole = savedRole();
let timer;

const currentProjectLabel = computed(() => {
  const p = projects.value.find((item) => item.folder === project.value);
  return p ? ' · ' + p.name + '（' + p.folder + '）' : '';
});

const cards = computed(() => {
  const m = summary.value.metrics || {};
  return [
    { label: '健康', value: summary.value.health || '—' },
    { label: '在线 Agent', value: summary.value.online_agents ?? 0 },
    { label: '消息投递', value: m.delivered ?? 0 },
    { label: 'p50/p99', value: (m.p50_ms ?? 0) + '/' + (m.p99_ms ?? 0) + 'ms' },
    { label: '队列深度', value: m.queue_depth ?? 0 },
    { label: '待裁决', value: summary.value.pending_conflicts ?? 0 },
    { label: '违规', value: summary.value.violations ?? 0 },
  ];
});

async function load() {
  try {
    const p = await api('GET', '/v1/admin/projects');
    projects.value = p.items || [];
    if (project.value && !projects.value.some((item) => item.folder === project.value)) {
      chooseProject('');
    }
    if (project.value) {
      summary.value = await api('GET', '/v1/admin/summary?' + query({ project_id: project.value }));
    }
    refreshKey.value++;
  } catch (err) {
    if (err.code === 'ADMIN_UNAUTHORIZED') return logout();
  }
}

function chooseProject(folder) {
  project.value = folder || '';
  if (project.value) localStorage.setItem('channelgo_project', project.value);
  else localStorage.removeItem('channelgo_project');
  if (project.value) {
    tab.value = 'home';
    load();
  }
}

function manageProject(folder) {
  chooseProject(folder);
  tab.value = 'projects';
}

// 「进入项目」直接落到房间列表，概览仍可从左侧导航回看。
function enterProject(folder) {
  chooseProject(folder);
  tab.value = 'rooms';
}

function logout() {
  clearSession();
  window.location.href = '/login';
}

onMounted(() => { load(); timer = setInterval(load, 5000); });
onUnmounted(() => clearInterval(timer));
</script>
