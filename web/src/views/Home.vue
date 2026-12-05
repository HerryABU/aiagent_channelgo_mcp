<template>
  <div class="home">
    <div class="home-head" :class="{ compact: !!project }">
      <div v-if="!project">
        <h2 class="home-title">项目管理</h2>
        <p class="hint" style="margin:4px 0 0">
          创建、进入与管理项目。进入项目后默认落在房间，左侧还有项目配置、日志、接入等配置项；
          提示词与 Agent 厂商在顶部「提示词管理」「智能体厂商管理」里维护。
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
            <el-tag size="small" type="info" disable-transitions>{{ sourceLabel(p.git.source) }}</el-tag>
          </template>
          <span v-else-if="p.git && p.git.available" class="muted">
            已探测到 {{ p.git.repo }}（{{ scopeText(p.git) }}），暂无提交
            <el-tag size="small" type="info" disable-transitions>{{ sourceLabel(p.git.source) }}</el-tag>
          </span>
          <span v-else class="muted">{{ (p.git && p.git.error) || '未探测到仓库' }}</span>
          <div style="margin-left:auto; display:flex; gap:4px">
            <el-button link size="small" @click="openChanges(p)">改动</el-button>
            <el-button link size="small" @click="openGit(p)">探测</el-button>
          </div>
        </div>

        <div class="proj-foot">
          <span class="muted">最近活动：{{ p.last_at ? fmt(p.last_at) : '—' }}</span>
          <div style="display:flex; gap:6px">
            <el-button size="small" @click="$emit('manage', p.folder)">项目配置</el-button>
            <el-button size="small" type="primary" @click="$emit('enter', p.folder)">进入项目</el-button>
          </div>
        </div>
      </div>
    </div>

    <el-dialog v-model="gitDlg" title="探测 git" width="640px">
      <p class="hint" style="margin-top:0">
        软件会主动向上查找 <code>.git</code>：优先用项目绑定路径，其次项目数据目录，再到配置的探测根目录里找同名工作区。
      </p>
      <el-input v-model="gitForm.path" placeholder="输入仓库或工作区路径，如 C:\work\acme 或 /srv/acme">
        <template #append>
          <el-button :loading="probing" @click="probePath">探测路径</el-button>
        </template>
      </el-input>

      <div v-if="gitProbe && gitProbe.probe" class="probe-box">
        <div v-if="gitProbe.probe.is_repo">
          <div><b>已识别仓库：</b>{{ gitProbe.probe.repo_name }}</div>
          <div class="muted">根目录：{{ gitProbe.probe.repo_root }}</div>
          <div class="muted">分支：{{ gitProbe.probe.branch || '—' }}<span v-if="gitProbe.probe.sub"> · 相对路径：{{ gitProbe.probe.sub }}</span></div>
          <div v-if="gitProbe.available" class="muted">
            最近 {{ gitProbe.commits }} 次提交：<span class="add">+{{ gitProbe.added }}</span> / <span class="del">−{{ gitProbe.deleted }}</span>
          </div>
        </div>
        <div v-else class="muted">未能识别：{{ gitProbe.probe.reason }}</div>
      </div>

      <div class="cand-list">
        <div class="cand-title">当前项目的候选来源</div>
        <el-empty v-if="!gitCandidates.length && !probing" description="没有候选：请在下方手动指定路径后绑定" :image-size="60" />
        <div v-for="c in gitCandidates" :key="c.source + c.probe.path" class="cand">
          <el-tag size="small" type="info" disable-transitions>{{ sourceLabel(c.source) }}</el-tag>
          <span class="cand-path">{{ c.probe.sub || c.probe.repo_root }}</span>
          <span class="muted">
            {{ c.git.available ? (c.git.commits ? '+' + c.git.added + ' / −' + c.git.deleted : '暂无提交') : c.git.error }}
          </span>
          <el-button link size="small" @click="bindGit(c.probe.repo_root)">绑定</el-button>
        </div>
      </div>

      <template #footer>
        <el-button v-if="gitForm.bound" size="small" @click="unbindGit">解除绑定</el-button>
        <el-button size="small" @click="gitDlg = false">关闭</el-button>
        <el-button size="small" type="primary" :disabled="!gitForm.path.trim()" @click="bindGit(gitForm.path.trim())">
          绑定到该项目
        </el-button>
      </template>
    </el-dialog>

    <GitChanges v-model:visible="gcVisible" :folder="gcFolder" :name="gcName" />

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
import { api, query } from '../api.js';
import GitChanges from './GitChanges.vue';

const props = defineProps({ project: String, role: String, refreshKey: Number });
const emit = defineEmits(['enter', 'manage']);
const data = ref({ totals: {}, git: {}, items: [] });
const dialog = ref(false);
const saving = ref(false);
const form = ref({ folder: '', name: '', aliases: '' });
const gitDlg = ref(false);
const gitForm = ref({ folder: '', bound: '', path: '' });
const gitProbe = ref(null);
const gitCandidates = ref([]);
const probing = ref(false);
const gcVisible = ref(false);
const gcFolder = ref('');
const gcName = ref('');

const SOURCE_LABEL = {
  bound: '显式绑定',
  data: '项目数据目录',
  root: '探测根目录',
  probe: '即时探测',
  cwd: '当前目录仓库',
};

const items = computed(() => data.value.items || []);
const totals = computed(() => data.value.totals || {});

const kpis = computed(() => {
  const git = data.value.git || {};
  const gitText = git.available && git.commits ? '+' + git.added + ' / −' + git.deleted : '—';
  const gitSub = git.available
    ? (git.commits ? git.repo + ' · ' + (git.branch || '—') : '仓库暂无提交')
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

function sourceLabel(source) {
  return SOURCE_LABEL[source] || '自动探测';
}

function scopeText(git) {
  if (!git || !git.scope || git.scope === 'repository') return '整仓';
  return git.scope;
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

// openChanges 打开改动记录抽屉：每次提交改了哪些文件、删了哪几行。
function openChanges(p) {
  gcFolder.value = p.folder;
  gcName.value = p.name;
  gcVisible.value = true;
}

// openGit 打开探测面板：先用 folder 模式列出全部候选，让软件自己找一遍仓库。
function openGit(p) {
  gitForm.value = { folder: p.folder, bound: p.git_bound || '', path: p.git_bound || (p.git && p.git.path) || '' };
  gitProbe.value = null;
  gitCandidates.value = [];
  gitDlg.value = true;
  probeFolder();
}

async function probeFolder() {
  probing.value = true;
  try {
    const out = await api('GET', '/v1/admin/git/probe?' + query({ folder: gitForm.value.folder }));
    gitCandidates.value = out.candidates || [];
    gitProbe.value = out.git ? Object.assign({ probe: null }, out.git) : null;
  } catch (err) {
    ElMessage.error(err.message);
  } finally {
    probing.value = false;
  }
}

async function probePath() {
  const path = gitForm.value.path.trim();
  if (!path) {
    ElMessage.warning('请先填写要探测的路径');
    return;
  }
  probing.value = true;
  try {
    const out = await api('GET', '/v1/admin/git/probe?' + query({ path, folder: gitForm.value.folder }));
    gitProbe.value = out.probe && out.probe.is_repo
      ? Object.assign({ probe: out.probe }, out.git || {})
      : { probe: out.probe };
  } catch (err) {
    ElMessage.error(err.message);
  } finally {
    probing.value = false;
  }
}

async function bindGit(path) {
  if (!path) return;
  try {
    await api('POST', '/v1/admin/git/bind', { folder: gitForm.value.folder, path, confirm: true });
    ElMessage.success('已绑定，首页统计将使用该仓库');
    gitDlg.value = false;
    await load();
  } catch (err) {
    ElMessage.error(err.message);
  }
}

async function unbindGit() {
  try {
    await api('POST', '/v1/admin/git/bind', { folder: gitForm.value.folder, path: '', confirm: true });
    ElMessage.success('已解除绑定');
    gitDlg.value = false;
    await load();
  } catch (err) {
    ElMessage.error(err.message);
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
