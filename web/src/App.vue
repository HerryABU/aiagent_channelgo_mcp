<template>
  <div class="topbar">
    <div class="brand"><span style="color:#047857">●</span> channelgo <small>协作总线操控台</small></div>
    <div style="display:flex; gap:10px; align-items:center">
      <el-select v-model="project" size="small" style="width:220px" @change="load">
        <el-option v-for="p in projects" :key="p.folder" :label="p.name + ' (' + p.folder + ')'" :value="p.folder" />
      </el-select>
      <el-tag size="small">角色 {{ userRole }}</el-tag>
      <el-button size="small" @click="logout">退出</el-button>
    </div>
  </div>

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
        <h2>{{ tabs.find((t) => t.key === tab)?.label }}</h2>
        <el-button size="small" @click="load">刷新</el-button>
      </div>
      <component :is="views[tab]" :project="project" :role="userRole" :refresh-key="refreshKey" />
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { api, clearSession, query, role as savedRole } from './api.js';
import Logs from './views/Logs.vue';
import Events from './views/Events.vue';
import Access from './views/Access.vue';
import Projects from './views/Projects.vue';
import Memory from './views/Memory.vue';
import Audit from './views/Audit.vue';

const tabs = [
  { key: 'logs', label: '日志控制台' },
  { key: 'events', label: '会话与事件' },
  { key: 'access', label: '接入与通道' },
  { key: 'projects', label: '项目管理' },
  { key: 'memory', label: '公共记忆与裁决' },
  { key: 'audit', label: '审计与行动' },
];
const views = { logs: Logs, events: Events, access: Access, projects: Projects, memory: Memory, audit: Audit };
const tab = ref('logs');
const project = ref('default');
const projects = ref([]);
const summary = ref({});
const refreshKey = ref(0);
const userRole = savedRole();
let timer;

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
    project.value = p.current || project.value;
    summary.value = await api('GET', '/v1/admin/summary?' + query({ project_id: project.value }));
    refreshKey.value++;
  } catch (err) {
    if (err.code === 'ADMIN_UNAUTHORIZED') return logout();
  }
}

function logout() {
  clearSession();
  window.location.href = '/login';
}

onMounted(() => { load(); timer = setInterval(load, 5000); });
onUnmounted(() => clearInterval(timer));
</script>
