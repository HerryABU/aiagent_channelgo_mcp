<template>
  <div class="topbar">
    <div class="brand"><span style="color:#047857">●</span> channelgo <small>协作总线操控台</small></div>
    <div style="display:flex; gap:10px; align-items:center; flex-wrap:wrap">
      <span v-if="currentProjectLabel" class="crumb-cur">{{ currentProjectLabel }}</span>
      <el-select v-model="project" size="small" style="width:240px" placeholder="未选择项目" clearable @change="switchProject">
        <el-option v-for="p in projects" :key="p.folder" :label="p.name + ' (' + p.folder + ')'" :value="p.folder" />
      </el-select>
      <el-tag size="small">角色 {{ userRole }}</el-tag>
      <el-button size="small" @click="logout">退出</el-button>
    </div>
  </div>

  <div class="sections">
    <button v-for="s in sections" :key="s.key" class="sect" :class="{ active: section === s.key }" @click="goSection(s.key)">
      <span class="sect-name">{{ s.label }}</span>
      <span class="sect-sub">{{ s.sub }}</span>
    </button>
  </div>

  <!-- 项目管理：未选项目时是项目列表与总览 -->
  <div v-if="section === 'projects' && !project" class="gate">
    <Home :project="project" :role="userRole" :refresh-key="refreshKey" @enter="enterProject" @manage="manageProject" />
  </div>

  <!-- 项目管理：选中项目后进入项目内部：房间 + 其它配置 -->
  <template v-else-if="section === 'projects'">
    <div class="proj-bar">
      <el-button link size="small" @click="backToList">← 返回项目列表</el-button>
      <span class="proj-bar-name">{{ currentProjectLabel }}</span>
      <span class="hint" style="margin:0">房间 ID 即消息 session_id；下列各项都是该项目的配置。</span>
    </div>

    <div class="cards">
      <div class="card" v-for="c in cards" :key="c.label">
        <div class="label">{{ c.label }}</div><div class="value">{{ c.value }}</div>
      </div>
    </div>

    <div class="layout">
      <div class="nav">
        <button v-for="t in projectTabs" :key="t.key" :class="{ active: tab === t.key }" @click="tab = t.key">{{ t.label }}</button>
      </div>
      <div class="panel">
        <div class="panel-head">
          <h2>{{ tabLabel }}<small class="panel-sub">{{ currentProjectLabel }}</small></h2>
          <el-button size="small" @click="load">刷新</el-button>
        </div>
        <component :is="projectViews[tab]" :project="project" :role="userRole" :refresh-key="refreshKey"
          @enter="enterProject" @manage="manageProject" />
      </div>
    </div>
  </template>

  <!-- 提示词管理 / 智能体厂商管理：全局页面，不依赖项目 -->
  <div v-else class="layout single">
    <div class="panel wide">
      <component :is="pageViews[section]" :role="userRole" :refresh-key="refreshKey" />
    </div>
  </div>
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
import Prompts from './views/Prompts.vue';
import Vendors from './views/Vendors.vue';

// 顶层三块：项目管理（进入项目后是房间与配置）、提示词管理、智能体厂商管理。
const sections = [
  { key: 'projects', label: '项目管理', sub: '创建 · 进入 · 统计' },
  { key: 'prompts', label: '提示词管理', sub: '全局与厂商模板' },
  { key: 'vendors', label: '智能体厂商管理', sub: 'workbuddy · codex · coder' },
];
const projectTabs = [
  { key: 'rooms', label: '房间' },
  { key: 'settings', label: '项目配置' },
  { key: 'events', label: '会话与事件' },
  { key: 'logs', label: '日志控制台' },
  { key: 'access', label: '接入与通道' },
  { key: 'memory', label: '公共记忆与裁决' },
  { key: 'audit', label: '审计与行动' },
];
const projectViews = {
  rooms: Rooms, settings: Projects, events: Events, logs: Logs, access: Access, memory: Memory, audit: Audit,
};
const pageViews = { prompts: Prompts, vendors: Vendors };

const section = ref(localStorage.getItem('channelgo_section') || 'projects');
const tab = ref('rooms');
const project = ref(localStorage.getItem('channelgo_project') || '');
const projects = ref([]);
const summary = ref({});
const refreshKey = ref(0);
const userRole = savedRole();
let timer;

const currentProjectLabel = computed(() => {
  const p = projects.value.find((item) => item.folder === project.value);
  return p ? p.name + '（' + p.folder + '）' : '';
});
const tabLabel = computed(() => (projectTabs.find((t) => t.key === tab.value) || {}).label || '');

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
      project.value = '';
      localStorage.removeItem('channelgo_project');
    }
    if (project.value) {
      summary.value = await api('GET', '/v1/admin/summary?' + query({ project_id: project.value }));
    }
    refreshKey.value++;
  } catch (err) {
    if (err.code === 'ADMIN_UNAUTHORIZED') return logout();
  }
}

// goSection 切顶层视图：离开项目管理时保留当前项目选择，回来即可继续。
function goSection(key) {
  section.value = key;
  localStorage.setItem('channelgo_section', key);
  if (key !== 'projects') return;
  tab.value = project.value ? 'rooms' : 'rooms';
  load();
}

function switchProject(folder) {
  project.value = folder || '';
  if (folder) {
    localStorage.setItem('channelgo_project', folder);
    section.value = 'projects';
    localStorage.setItem('channelgo_section', 'projects');
    tab.value = 'rooms';
    load();
  } else {
    localStorage.removeItem('channelgo_project');
  }
}

// 进入项目 = 落到房间；项目配置在左侧导航里单独一项。
function enterProject(folder) {
  switchProject(folder);
}

// 管理项目 = 进入项目并定位到项目配置。
function manageProject(folder) {
  switchProject(folder);
  tab.value = 'settings';
}

function backToList() {
  project.value = '';
  localStorage.removeItem('channelgo_project');
  tab.value = 'rooms';
  load();
}

function logout() {
  clearSession();
  window.location.href = '/login';
}

onMounted(() => {
  load();
  // 只有项目视图需要轮询；提示词与厂商页是静态登记表，定时刷新会打断正在编辑的草稿。
  timer = setInterval(() => {
    if (section.value === 'projects') load();
  }, 5000);
});
onUnmounted(() => clearInterval(timer));
</script>
