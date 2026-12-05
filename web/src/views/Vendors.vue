<template>
  <div>
    <div class="page-head">
      <div>
        <h2 class="page-title">智能体厂商管理</h2>
        <p class="hint" style="margin:4px 0 0">
          厂商是 Agent 的运行环境或提供方，如 WorkBuddy、Codex、Coder；签发 Key 时的「厂商 ID」取自这里，提示词模板也按厂商挂载。
        </p>
      </div>
      <div style="display:flex; gap:8px">
        <el-button size="small" @click="load">刷新</el-button>
        <el-button size="small" type="primary" :disabled="role === 'readonly'" @click="openCreate">新增厂商</el-button>
      </div>
    </div>

    <div class="vendor-grid">
      <div v-for="v in items" :key="v.id" class="vendor-card" :class="{ off: !v.enabled }">
        <div class="vendor-top">
          <div>
            <div class="vendor-name">{{ v.name }}<el-tag v-if="v.builtin" size="small" type="info" disable-transitions>内置</el-tag>
              <el-tag v-if="!v.enabled" size="small" type="warning" disable-transitions>停用</el-tag>
            </div>
            <div class="vendor-id">vendor_id: {{ v.id }}</div>
          </div>
          <el-tag size="small" disable-transitions>{{ kindLabel(v.kind) }}</el-tag>
        </div>

        <div class="vendor-meta">
          <span v-if="v.homepage" class="muted">{{ v.homepage }}</span>
          <span v-else class="muted">未填主页</span>
        </div>

        <div class="vendor-stats">
          <div><b>{{ v.keys || 0 }}</b><span>有效 Key</span></div>
          <div><b>{{ (v.agent_names || []).length }}</b><span>已接入 Agent</span></div>
          <div><b>{{ v.template_saved ? '自定义' : '内置' }}</b><span>提示词</span></div>
        </div>

        <div class="vendor-agents">
          <span class="muted">默认 Agent：</span>
          <span v-if="(v.agents || []).length">{{ (v.agents || []).join('、') }}</span>
          <span v-else class="muted">—</span>
          <template v-if="(v.agent_names || []).length">
            <span class="muted">｜实际接入：</span>{{ (v.agent_names || []).join('、') }}
          </template>
        </div>
        <div v-if="v.notes" class="vendor-notes">{{ v.notes }}</div>

        <div class="vendor-foot">
          <span class="muted">{{ v.updated_at ? '更新于 ' + fmt(v.updated_at) : '' }}</span>
          <div style="display:flex; gap:6px">
            <el-button size="small" :disabled="role === 'readonly'" @click="openEdit(v)">编辑</el-button>
            <el-button size="small" :disabled="role === 'readonly' || v.builtin" @click="remove(v)">删除</el-button>
          </div>
        </div>
      </div>
    </div>

    <el-dialog v-model="dialog" :title="editing ? '编辑厂商：' + form.id : '新增厂商'" width="560px">
      <el-form label-position="top">
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="厂商 ID（key 的 vendor_id，创建后不可改）">
              <el-input v-model="form.id" :disabled="editing" placeholder="如 codex" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="显示名称"><el-input v-model="form.name" placeholder="如 Codex CLI" /></el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="类型">
              <el-select v-model="form.kind" style="width:100%">
                <el-option v-for="k in kinds" :key="k" :label="kindLabel(k)" :value="k" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="是否启用"><el-switch v-model="form.enabled" /></el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="主页（可留空）"><el-input v-model="form.homepage" placeholder="https://" /></el-form-item>
        <el-form-item label="默认 Agent 名（逗号分隔）">
          <el-input v-model="form.agents" placeholder="如 codex, codex-cli" />
        </el-form-item>
        <el-form-item label="备注"><el-input v-model="form.notes" type="textarea" :rows="2" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="dialog = false">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { api } from '../api.js';

const props = defineProps({ role: String, refreshKey: Number });
const items = ref([]);
const kinds = ref(['cli', 'ide', 'api', 'other']);
const dialog = ref(false);
const editing = ref(false);
const saving = ref(false);
const form = ref({ id: '', name: '', kind: 'cli', homepage: '', agents: '', notes: '', enabled: true });

const KIND_LABEL = { cli: '命令行', ide: '编辑器', api: '云端 API', other: '其它' };

function kindLabel(kind) {
  return KIND_LABEL[kind] || kind || '其它';
}

function fmt(v) {
  const d = new Date(v);
  return isNaN(d.getTime()) ? v : d.toLocaleString('zh-CN', { hour12: false });
}

async function load() {
  try {
    const d = await api('GET', '/v1/admin/vendors');
    items.value = d.items || [];
    if (d.kinds && d.kinds.length) kinds.value = d.kinds;
  } catch (err) {
    if (err.code !== 'ADMIN_UNAUTHORIZED') ElMessage.error(err.message);
  }
}

function openCreate() {
  editing.value = false;
  form.value = { id: '', name: '', kind: 'cli', homepage: '', agents: '', notes: '', enabled: true };
  dialog.value = true;
}

function openEdit(v) {
  editing.value = true;
  form.value = {
    id: v.id, name: v.name, kind: v.kind || 'other', homepage: v.homepage || '',
    agents: (v.agents || []).join(', '), notes: v.notes || '', enabled: Boolean(v.enabled),
  };
  dialog.value = true;
}

function agentList() {
  return String(form.value.agents || '').split(',').map((s) => s.trim()).filter(Boolean);
}

async function submit() {
  if (!String(form.value.id || '').trim() || !String(form.value.name || '').trim()) {
    ElMessage.warning('厂商 ID 与显示名称都必须填写');
    return;
  }
  saving.value = true;
  try {
    await api('POST', '/v1/admin/vendor/save', {
      id: form.value.id, name: form.value.name, kind: form.value.kind, homepage: form.value.homepage,
      agents: agentList(), notes: form.value.notes, enabled: form.value.enabled, confirm: true,
    });
    dialog.value = false;
    ElMessage.success('已保存');
    await load();
  } catch (err) {
    ElMessage.error(err.message);
  } finally {
    saving.value = false;
  }
}

async function remove(v) {
  try {
    await ElMessageBox.confirm('删除后该厂商的提示词模板一并移除，已签发的 key 记录保留但厂商将不再登记。', '删除厂商 ' + v.name, { type: 'warning' });
  } catch {
    return;
  }
  try {
    await api('POST', '/v1/admin/vendor/delete', { id: v.id, confirm: true });
    ElMessage.success('已删除');
    await load();
  } catch (err) {
    ElMessage.error(err.message);
  }
}

watch(() => props.refreshKey, load, { immediate: true });
</script>
