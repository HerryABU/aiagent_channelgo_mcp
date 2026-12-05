<template>
  <div>
    <div class="page-head">
      <div>
        <h2 class="page-title">提示词管理</h2>
        <p class="hint" style="margin:4px 0 0">
          「系统提示词」告知 Agent 本软件如何使用，握手时下发；接入模板则是签发 Key 时给 Agent 的连接说明。
          厂商级模板优先于全局模板；两者都没有时，使用内置完整提示词。正文支持 <code v-pre>{{变量}}</code>，未定义的占位符会原样保留。
        </p>
      </div>
      <div style="display:flex; gap:8px">
        <el-button size="small" @click="load">刷新</el-button>
        <el-button size="small" :disabled="role === 'readonly' || !draft.saved" @click="reset">恢复内置</el-button>
        <el-button size="small" type="primary" :disabled="role === 'readonly'" :loading="saving" @click="save">保存模板</el-button>
      </div>
    </div>

    <div class="prompt-layout">
      <div class="prompt-list">
        <div class="prompt-list-title">模板作用域</div>
        <button v-for="t in scopeItems" :key="t.id" class="prompt-item" :class="{ active: current === t.id }" @click="select(t.id)">
          <div class="prompt-item-name">{{ t.label }}</div>
          <div class="prompt-item-sub">{{ t.sub }}</div>
          <el-tag v-if="t.saved" size="small" type="success" disable-transitions>自定义</el-tag>
          <el-tag v-else size="small" type="info" disable-transitions>内置</el-tag>
        </button>
      </div>

      <div class="prompt-editor">
        <div class="prompt-editor-head">
          <el-input v-model="draft.name" size="small" style="max-width:260px" placeholder="模板名称" />
          <el-select v-model="previewKey" size="small" style="width:220px" clearable placeholder="预览用 Key（可空）">
            <el-option v-for="k in keys" :key="k.id" :label="k.name + ' · ' + k.vendor_id + '/' + k.agent_name" :value="k.id" />
          </el-select>
          <el-button size="small" @click="preview">预览渲染</el-button>
          <el-button size="small" :disabled="role === 'readonly'" @click="fillSkeleton">{{ draft.scope === 'system' ? '载入内置说明' : '填入默认骨架' }}</el-button>
          <span class="hint" style="margin:0">{{ draft.saved ? '已保存为自定义模板' : '当前未自定义，使用内置提示词' }}</span>
        </div>

        <div class="var-bar">
          <span class="muted">插入变量：</span>
          <el-tag v-for="v in variables" :key="v.name" size="small" class="var-chip" :title="v.desc" @click="insert('{{' + v.name + '}}')">
            {{ v.name }}
          </el-tag>
        </div>

        <el-input ref="bodyRef" v-model="draft.body" type="textarea" :rows="22" class="prompt-body"
          placeholder="留空则继续使用内置提示词；也可以点右上角按钮载入内置内容起步。" />
      </div>
    </div>

    <el-drawer v-model="drawer" title="渲染预览" size="46%">
      <div class="hint" style="margin-top:0">
        来源：{{ previewSource }}；未填 Key 时用厂商默认参数（key 为占位符）。
      </div>
      <pre class="prompt-preview">{{ previewText }}</pre>
      <div style="margin-top:10px">
        <el-button size="small" @click="copyPreview">复制提示词</el-button>
      </div>
      <div class="var-table">
        <div class="muted" style="margin-bottom:6px">本次使用的变量</div>
        <div v-for="(val, key) in previewVars" :key="key" class="var-row">
          <code>{{ key }}</code><span>{{ val }}</span>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, watch } from 'vue';
import { ElMessage } from 'element-plus';
import { api } from '../api.js';

const props = defineProps({ role: String, refreshKey: Number });
const current = ref('system');
const variables = ref([]);
const defaultBody = ref('');
const systemSaved = ref(false);
const globalSaved = ref(false);
const vendors = ref([]);
const keys = ref([]);
const saving = ref(false);
const draft = ref({ id: 'global', name: '', body: '', scope: 'global', vendor_id: '', saved: false });
const previewKey = ref('');
const drawer = ref(false);
const previewText = ref('');
const previewVars = ref({});
const previewSource = ref('');
const bodyRef = ref(null);
let loadedOnce = false;

const scopeItems = computed(() => {
  const list = [
    { id: 'system', label: '系统提示词', sub: '软件用法 · 握手时下发', saved: systemSaved.value },
    { id: 'global', label: '全局默认模板', sub: '所有厂商的兜底', saved: globalSaved.value },
  ];
  return list.concat(vendors.value.map((v) => ({
    id: 'vendor:' + v.id, label: v.name, sub: 'vendor_id: ' + v.id,
    saved: Boolean(v.template_saved && v.template_id === 'vendor:' + v.id),
  })));
});

async function load() {
  try {
    const [p, v, sys] = await Promise.all([
      api('GET', '/v1/admin/prompts'),
      api('GET', '/v1/admin/vendors'),
      api('GET', '/v1/admin/system-prompt'),
    ]);
    variables.value = sys.variables || p.variables || [];
    defaultBody.value = sys.default_body || p.default_body || '';
    systemSaved.value = Boolean(sys.saved);
    globalSaved.value = Boolean(p.global_template);
    vendors.value = v.items || [];
    // 只在本页首次载入时挂钩模板；后续定时刷新不覆盖正在编辑的草稿。
    if (!loadedOnce) {
      loadedOnce = true;
      await loadTemplate(current.value);
    }
    if (!keys.value.length) {
      const k = await api('GET', '/v1/admin/keys');
      keys.value = k.items || [];
    }
  } catch (err) {
    if (err.code !== 'ADMIN_UNAUTHORIZED') ElMessage.error(err.message);
  }
}

async function loadTemplate(id) {
  current.value = id;
  if (id === 'system') {
    const d = await api('GET', '/v1/admin/system-prompt');
    draft.value = {
      id: 'system', name: d.name || '系统提示词（软件用法）', body: d.body || '',
      scope: 'system', vendor_id: '', saved: Boolean(d.saved),
    };
    return;
  }
  const d = await api('GET', '/v1/admin/prompt?id=' + encodeURIComponent(id));
  const tpl = d.template || {};
  draft.value = {
    id, name: tpl.name || '', body: d.saved ? (tpl.body || '') : '',
    scope: tpl.scope || 'global', vendor_id: tpl.vendor_id || '', saved: Boolean(d.saved),
  };
}

async function select(id) {
  await loadTemplate(id);
}

function fillSkeleton() {
  if (!draft.value.body.trim()) draft.value.body = defaultBody.value;
}

function insert(text) {
  const el = bodyRef.value?.textarea;
  const body = draft.value.body || '';
  if (!el) {
    draft.value.body = body + text;
    return;
  }
  const start = el.selectionStart ?? body.length;
  const end = el.selectionEnd ?? body.length;
  draft.value.body = body.slice(0, start) + text + body.slice(end);
  nextTick(() => {
    el.focus();
    el.selectionStart = el.selectionEnd = start + text.length;
  });
}

async function save() {
  if (!draft.value.body.trim()) {
    ElMessage.warning('模板正文不能为空；想回退到内置提示词请点「恢复内置」');
    return;
  }
  saving.value = true;
  try {
    if (draft.value.scope === 'system') {
      await api('POST', '/v1/admin/system-prompt/save', { body: draft.value.body, confirm: true });
      draft.value.saved = true;
      ElMessage.success('系统提示词已保存，Agent 握手时即刻按此下发');
    } else {
      const out = await api('POST', '/v1/admin/prompt/save', {
        scope: draft.value.scope, vendor_id: draft.value.vendor_id,
        name: draft.value.name, body: draft.value.body, confirm: true,
      });
      draft.value.saved = true;
      draft.value.name = out.template.name;
      ElMessage.success('模板已保存，签发提示词即刻按此渲染');
    }
    await load();
  } catch (err) {
    ElMessage.error(err.message);
  } finally {
    saving.value = false;
  }
}

async function reset() {
  try {
    if (draft.value.scope === 'system') {
      await api('POST', '/v1/admin/system-prompt/reset', { confirm: true });
    } else {
      await api('POST', '/v1/admin/prompt/reset', { id: draft.value.id, confirm: true });
    }
    ElMessage.success('已恢复内置提示词');
    await load();
    await loadTemplate(draft.value.id);
  } catch (err) {
    ElMessage.error(err.message);
  }
}

async function preview() {
  try {
    // 系统提示词与接入模板共用渲染预览：传任意 body，变量按所选 Key/厂商渲染。
    const out = await api('POST', '/v1/admin/prompt/preview', {
      id: draft.value.scope === 'system' ? 'global' : draft.value.id,
      body: draft.value.body, key_id: previewKey.value, vendor_id: draft.value.vendor_id,
    });
    previewText.value = out.prompt;
    previewVars.value = out.vars || {};
    previewSource.value = draft.value.saved ? draft.value.id : '当前草稿';
    drawer.value = true;
  } catch (err) {
    ElMessage.error(err.message);
  }
}

async function copyPreview() {
  try {
    await navigator.clipboard.writeText(previewText.value);
    ElMessage.success('已复制');
  } catch {
    ElMessage.warning('复制失败，请手动选择文本');
  }
}

watch(() => props.refreshKey, load, { immediate: true });
</script>
