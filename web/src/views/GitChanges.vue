<template>
  <el-drawer :model-value="visible" :title="title" size="86%" destroy-on-close
    @update:model-value="$emit('update:visible', $event)">
    <div class="gc" v-loading="loading">
      <div class="gc-head">
        <span class="gc-repo">{{ history.repo || '未探测到仓库' }}</span>
        <el-tag v-if="history.branch" size="small" disable-transitions>{{ history.branch }}</el-tag>
        <el-tag v-if="history.source" size="small" type="info" disable-transitions>{{ sourceLabel(history.source) }}</el-tag>
        <span class="muted">范围：{{ scopeText(history) }}</span>
        <span class="muted" style="margin-left:auto">已显示 {{ commits.length }} 次提交</span>
        <el-button size="small" @click="reload">刷新</el-button>
      </div>

      <el-alert v-if="!history.available" type="warning" :closable="false" show-icon
        :title="history.error || '未探测到该项目的 git 仓库'" />

      <div v-else class="gc-body">
        <div class="gc-list">
          <div v-for="c in commits" :key="c.hash" class="gc-item" :class="{ active: c.hash === hash }"
            @click="openCommit(c)">
            <div class="gc-line1">
              <span class="gc-hash">{{ c.short }}</span>
              <span class="gc-subj" :title="c.subject">{{ c.subject }}</span>
            </div>
            <div class="gc-line2">
              <span class="add">+{{ c.added }}</span>
              <span class="del">−{{ c.deleted }}</span>
              <span class="muted">{{ c.file_count }} 个文件 · {{ c.author }}</span>
            </div>
            <div class="gc-line2 muted">{{ fmt(c.when) }}</div>
          </div>
          <div v-if="!commits.length" class="muted" style="padding:8px">这个范围还没有提交</div>
          <el-button v-if="history.has_more" size="small" text :loading="moreLoading" @click="loadMore">
            加载更早的提交
          </el-button>
        </div>

        <div class="gc-detail">
          <el-empty v-if="!hash" description="左侧选一次提交，查看它改了哪些文件、删了哪些内容" :image-size="70" />
          <template v-else>
            <div class="gc-commit">
              <div><b>{{ current.subject }}</b></div>
              <div class="muted">
                {{ current.hash }} · {{ current.author }} · {{ fmt(current.when) }}
                <span class="add">+{{ current.added }}</span>
                <span class="del">−{{ current.deleted }}</span>
              </div>
            </div>

            <div class="gc-files">
              <div v-for="f in current.files" :key="f.path" class="gc-file" :class="{ active: f.path === path }"
                @click="openFile(f.path)">
                <span class="gc-path">{{ f.path }}</span>
                <el-tag v-if="f.binary" size="small" type="info" disable-transitions>二进制</el-tag>
                <span class="add">+{{ f.added }}</span>
                <span class="del">−{{ f.deleted }}</span>
              </div>
              <div v-if="current.truncated_files" class="muted">另有 {{ current.truncated_files }} 个文件未列出</div>
              <div class="gc-actions">
                <el-button size="small" text @click="openAll">展开全部差异</el-button>
                <span class="muted">或点某个文件，只看它的改动</span>
              </div>
            </div>

            <div class="gc-diff">
              <el-empty v-if="!diffs.length" description="点文件名或「展开全部差异」查看逐行删改" :image-size="60" />
              <div v-for="d in diffs" :key="d.path" class="gc-file-diff">
                <div class="gc-file-head">
                  <span class="gc-path">{{ d.path }}</span>
                  <span class="add">+{{ d.added }}</span>
                  <span class="del">−{{ d.deleted }}</span>
                  <el-tag v-if="d.binary" size="small" type="info" disable-transitions>二进制</el-tag>
                  <el-tag v-if="d.truncated" size="small" type="warning" disable-transitions>行数超限已截断</el-tag>
                </div>
                <div v-for="(h, hi) in d.hunks" :key="hi" class="gc-hunk">
                  <div class="gc-hunk-head">{{ h.header }}</div>
                  <div v-for="(l, li) in h.lines" :key="li" class="gc-dline" :class="l.op">
                    <span class="gc-sign">{{ l.op === 'add' ? '+' : l.op === 'del' ? '-' : ' ' }}</span>
                    <span class="gc-text">{{ l.text }}</span>
                  </div>
                </div>
                <div v-if="!d.hunks.length && !d.binary" class="muted" style="padding:4px 10px">无文本差异</div>
              </div>
            </div>
          </template>
        </div>
      </div>

      <div class="hint" style="margin-top:10px">
        Agent 也能读到同一份改动：<code>GET /v1/git/changes?limit=20</code> 取清单，
        <code>GET /v1/git/commit?hash=…&amp;all=1</code> 取逐行删改（只读，无需管理端口令）。
      </div>
    </div>
  </el-drawer>
</template>

<script setup>
import { computed, ref, watch } from 'vue';
import { ElMessage } from 'element-plus';
import { api, query } from '../api.js';

const props = defineProps({ visible: Boolean, folder: String, name: String });
defineEmits(['update:visible']);

const SOURCE_LABEL = {
  bound: '显式绑定', data: '项目数据目录', root: '探测根目录', probe: '即时探测', cwd: '当前目录仓库',
};

const history = ref({ commits: [] });
const current = ref({});
const diffs = ref([]);
const hash = ref('');
const path = ref('');
const loading = ref(false);
const moreLoading = ref(false);

const commits = computed(() => history.value.commits || []);
const title = computed(() => '改动记录 · ' + (props.name || props.folder || ''));

function sourceLabel(source) {
  return SOURCE_LABEL[source] || '自动探测';
}

function scopeText(h) {
  if (!h || !h.scope || h.scope === 'repository') return '整仓';
  return h.scope;
}

function fmt(v) {
  const d = new Date(v);
  return isNaN(d.getTime()) ? v : d.toLocaleString('zh-CN', { hour12: false });
}

async function fetchHistory(skip) {
  const out = await api('GET', '/v1/admin/git/commits?' + query({ folder: props.folder, limit: 30, skip }));
  return out.history || {};
}

async function reload() {
  if (!props.folder) return;
  loading.value = true;
  try {
    history.value = await fetchHistory(0);
    hash.value = '';
    current.value = {};
    diffs.value = [];
    path.value = '';
    if (commits.value.length) openCommit(commits.value[0]);
  } catch (err) {
    ElMessage.error(err.message);
  } finally {
    loading.value = false;
  }
}

async function loadMore() {
  moreLoading.value = true;
  try {
    const more = await fetchHistory(commits.value.length);
    history.value = Object.assign({}, more, {
      commits: commits.value.concat(more.commits || []),
      has_more: !!more.has_more,
    });
  } catch (err) {
    ElMessage.error(err.message);
  } finally {
    moreLoading.value = false;
  }
}

// openCommit 先拿文件清单；逐行内容按文件点开时再取，避免一次拉太多。
async function openCommit(c) {
  if (hash.value === c.hash) return;
  hash.value = c.hash;
  path.value = '';
  diffs.value = [];
  current.value = c;
  try {
    const out = await api('GET', '/v1/admin/git/commit?' + query({ folder: props.folder, hash: c.hash }));
    current.value = out.commit || c;
  } catch (err) {
    ElMessage.error(err.message);
  }
}

async function openFile(filePath) {
  path.value = filePath;
  try {
    const out = await api('GET', '/v1/admin/git/commit?' + query({ folder: props.folder, hash: hash.value, path: filePath }));
    diffs.value = out.diffs || [];
  } catch (err) {
    ElMessage.error(err.message);
  }
}

async function openAll() {
  path.value = '';
  try {
    const out = await api('GET', '/v1/admin/git/commit?' + query({ folder: props.folder, hash: hash.value, all: 1, files: 10 }));
    diffs.value = out.diffs || [];
  } catch (err) {
    ElMessage.error(err.message);
  }
}

watch(() => [props.visible, props.folder], () => {
  if (props.visible && props.folder) reload();
});
</script>
