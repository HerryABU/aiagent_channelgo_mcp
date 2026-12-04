<template>
  <div class="home">
    <div class="home-head" :class="{ compact: !!project }">
      <div v-if="!project">
        <h2 class="home-title">项目工作台</h2>
        <p class="hint" style="margin:4px 0 0">
          创建、进入与管理项目；统计覆盖房间、会话、消息、接入 Key 与仓库 git 增删。
        </p>
      </div>
      <div style="display:flex; gap:8px">
        <el-button v-if="!project" size="small" @click="load">刷新</el-button>
        <el-button size="small" type="primary" :disabled="role !== 'admin'" @click="openCreate">新建项目</el-button>
      </div>
    </div>

    <div class="kpi">
      <div class="card" v-for="k in kpis" :key="k.label">
        <div class="label">{{ k.label }}</div>
        <div class="value" :class="k.tone">{{ k.value }}</div>
        <div class="kpi-sub">{{ k.sub }}</div>
      </div>
    </div>

    <el-empty v-if="!items.length" description="还没有项目，点右上角新建" />

    <div class="proj-grid">
      <div v-for="p in items" :key="p.folder" class="proj-card" :class="{ current: p.folder === project }">
        <div>
          <div class="proj-name">
            {{ p.name }}
            <el-tag v-if="p.folder === project" size="small" type="success">当前</el-tag>
          </div>
          <div class="proj-folder">文件夹：{{ p.folder }}</div>
          <div class="proj-folder">别名：{{ (p.aliases || []).join('、') || '—' }}</div>
        </div>

        <div class="proj-stats">
          <div><b>{{ p.rooms }}</b><span>房间</span></div>
          <div><b>{{ p.sessions }}</b><span>会话</span></div>
          <div><b>{{ p.messages }}</b><span>消息</span></div>
          <div><b>{{ p.keys }}</b><span>接入 Key</span></div>
        </div>

        <div class="git-line">
          <span class="git-label">git</span>
          <template v-if="p.git && p.git.available && p.git.commits">
            <span class="add">+{{ p.git.added }}</span>
            <span class="del">−{{ p.git.deleted }}</span>
            <span class="muted">· {{ p.git.commits }} 次提交 · {{ p.git.files }} 个文件</span>
          </template>
          <span v-else-if="p.git && p.git.available && p.git.mapped === false" class="muted">仓库内无此目录（整仓统计见上方）</span>
          <span v-else-if="p.git && p.git.available" class="muted">该目录暂无提交</span>
          <span v-else class="muted">{{ gitHint(p.git) }}</span>
        </div>

        <div class="proj-foot">
          <span class="muted">最近活动：{{ p.last_at ? fmt(p.last_at) : '—' }}</span>
          <div style="display:flex; gap:6px">
            <el-button size="small" @click="$emit('manage', p.folder)">管理</el-button>
            <el-button size="small" type="primary" @click="$emit('enter', p.folder)">进入</el-button>
          </div>
        </div>
      </div>
    </div>

    <el-dialog v-model="dialog" title="新建项目" width="520px">
      <el-form label-position="top">
        <el-form-item label="项目文件夹（存储身份，创建后不可改）">
          <el-input v-model="form.folder" placeholder="如 acme-web" />
        </el-form-item>
        <el-form-item label="项目名称">
          <el-input v-model="form.name" placeholder="如 Acme 前端" />
        </el-form-item>
        <el-form-item label="别名（逗号分隔，可留空）">
          <el-input v-model="form.aliases" placeholder="alice, bob" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="dialog = false">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="create">创建</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue';
import { ElMessage } from 'element-plus';
import { api } from '../api.js';

const props = defineProps({ project: String, role: String, refreshKey: Number });
const emit = defineEmits(['enter', 'manage']);
const data = ref({ totals: {}, git: {}, items: [] });
const dialog = ref(false);
const saving = ref(false);
const form = ref({ folder: '', name: '', aliases: '' });

const items = computed(() => data.value.items || []);
const totals = computed(() => data.value.totals || {});

const kpis = computed(() => {
  const git = data.value.git || {};
  const gitText = git.available && git.commits ? '+' + git.added + ' / −' + git.deleted : '—';
  const gitSub = git.available
    ? (git.commits ? git.commits + ' 次提交 · ' + (git.branch || '—') : '仓库暂无提交')
    : 'git 不可用';
  return [
    { label: '项目', value: totals.value.projects ?? items.value.length, sub: '个已登记' },
    { label: '房间', value: totals.value.rooms ?? 0, sub: '个项目内房间' },
    { label: '会话', value: totals.value.sessions ?? 0, sub: '按 session_id 去重' },
    { label: '消息', value: totals.value.messages ?? 0, sub: '累计收发' },
    { label: '活跃 Agent', value: totals.value.agents ?? 0, sub: '持有效 Key' },
    { label: '仓库 git', value: gitText, sub: gitSub, tone: git.available && git.commits ? 'git' : '' },
  ];
});

function gitHint(git) {
  if (!git) return 'git 统计不可用';
  if (!git.available) return '本机未检测到 git 仓库';
  return '无对应目录';
}

function fmt(v) {
  const d = new Date(v);
  return isNaN(d.getTime()) ? v : d.toLocaleString('zh-CN', { hour12: false });
}

async function load() {
  try {
    data.value = await api('GET', '/v1/admin/overview');
  } catch (err) {
    if (err.code !== 'ADMIN_UNAUTHORIZED') ElMessage.error(err.message);
  }
}

function openCreate() {
  form.value = { folder: '', name: '', aliases: '' };
  dialog.value = true;
}

async function create() {
  const folder = form.value.folder.trim();
  const name = form.value.name.trim();
  const aliases = String(form.value.aliases || '').split(',').map((s) => s.trim()).filter(Boolean);
  if (!folder || !name) {
    ElMessage.warning('文件夹与项目名称都必须填写');
    return;
  }
  saving.value = true;
  try {
    const prep = await api('POST', '/v1/admin/project/change/prepare', { action: 'create', folder, name, aliases });
    await api('POST', '/v1/admin/projects', {
      folder, name, aliases, ticket_id: prep.ticket.ticket_id, confirm: true,
    });
    dialog.value = false;
    ElMessage.success('项目已创建');
    await load();
  } catch (err) {
    ElMessage.error(err.message);
  } finally {
    saving.value = false;
  }
}

watch(() => props.refreshKey, load, { immediate: true });
</script>
