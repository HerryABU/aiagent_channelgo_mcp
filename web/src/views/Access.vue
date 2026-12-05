<template>
  <div>
    <el-radio-group v-model="section" size="small" style="margin-bottom:12px">
      <el-radio-button value="keys">接入与 Key</el-radio-button>
      <el-radio-button value="channels">通道与域</el-radio-button>
    </el-radio-group>

    <template v-if="section === 'keys'">
      <div style="margin-bottom:10px; display:flex; gap:8px; align-items:center; flex-wrap:wrap">
        <el-button type="primary" size="small" :disabled="role === 'readonly'" @click="openIssue">签发新 Key</el-button>
        <span class="hint">可自定义 key 明文与规则；生成后自动给出可复制的 Agent 提示词。</span>
      </div>
      <el-table :data="keys" size="small" border max-height="520">
        <el-table-column prop="id" label="ID" width="130" />
        <el-table-column prop="name" label="名称" width="110" />
        <el-table-column label="厂商 / Agent" width="170"><template #default="{ row }">{{ row.vendor_id }} / {{ row.agent_name }}</template></el-table-column>
        <el-table-column label="项目" width="140"><template #default="{ row }">{{ (row.projects || []).join(', ') }}</template></el-table-column>
        <el-table-column label="房间" width="140"><template #default="{ row }">{{ (row.rooms || []).join(', ') || '不限' }}</template></el-table-column>
        <el-table-column label="限速/并发" width="110"><template #default="{ row }">{{ row.rate_per_sec }}/s · {{ row.max_concurrent }}</template></el-table-column>
        <el-table-column prop="masked" label="Key" width="90" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }"><el-tag size="small" :type="row.status === 'active' ? 'success' : 'info'">{{ statusText(row.status) }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="260">
          <template #default="{ row }">
            <el-button size="small" :disabled="role === 'readonly'" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" :disabled="role === 'readonly'" @click="openPrompt(row)">提示词</el-button>
            <el-button size="small" :disabled="role === 'readonly'" @click="change(row, row.status === 'frozen' ? 'active' : 'frozen')">{{ row.status === 'frozen' ? '恢复' : '冻结' }}</el-button>
            <el-button size="small" type="danger" :disabled="role === 'readonly'" @click="change(row, 'revoked')">吊销</el-button>
          </template>
        </el-table-column>
      </el-table>
    </template>

    <el-table v-else :data="agents" size="small" border max-height="540">
      <el-table-column prop="name" label="Agent" width="160" />
      <el-table-column prop="vendor" label="厂商" width="120" />
      <el-table-column prop="domain" label="域" width="100" />
      <el-table-column label="状态"><template #default="{ row }">{{ row.connected ? '在线' : '离线' }}</template></el-table-column>
      <el-table-column label="投递"><template #default="{ row }">{{ row.paused ? '已暂停' : '投递中' }}</template></el-table-column>
      <el-table-column label="操作"><template #default="{ row }">
        <el-button size="small" :disabled="role === 'readonly'" @click="toggle(row)">{{ row.paused ? '恢复' : '暂停' }}</el-button>
      </template></el-table-column>
    </el-table>

    <el-dialog v-model="dialog" :title="editing ? '编辑 Key：' + form.id : '签发新 Key'" width="620px">
      <el-alert v-if="!editing" type="info" :closable="false" style="margin-bottom:12px"
        title="保存后会立即展示包含明文的接入提示词；请当场复制，明文不会再次展示。" />
      <el-form label-position="top">
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="名称"><el-input v-model="form.name" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="域"><el-input v-model="form.domain" /></el-form-item></el-col>
          <el-col :span="12">
            <el-form-item label="厂商（取自智能体厂商管理）">
              <el-select v-model="form.vendor_id" filterable allow-create default-first-option
                style="width:100%" placeholder="选择厂商，或直接输入 vendor_id">
                <el-option v-for="v in vendors" :key="v.id" :label="v.name + ' (' + v.id + ')'" :value="v.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12"><el-form-item label="Agent 名"><el-input v-model="form.agent_name" /></el-form-item></el-col>
        </el-row>
        <el-form-item label="可访问项目（文件夹）">
          <el-select v-model="form.projects" multiple filterable allow-create default-first-option style="width:100%" placeholder="选择项目，或输入文件夹后回车">
            <el-option v-for="p in projectOptions" :key="p.folder" :label="p.name + ' (' + p.folder + ')'" :value="p.folder" />
          </el-select>
        </el-form-item>
        <el-form-item label="可访问房间（留空表示不限）">
          <el-select v-model="form.rooms" multiple filterable allow-create default-first-option style="width:100%" placeholder="选择房间，或输入房间 ID 后回车">
            <el-option v-for="r in roomOptions" :key="r.id" :label="r.name + ' (' + r.id + ')'" :value="r.id" />
          </el-select>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12"><el-form-item label="限速（次/秒）"><el-input-number v-model="form.rate_per_sec" :min="0" :max="100000" style="width:100%" /></el-form-item></el-col>
          <el-col :span="12"><el-form-item label="并发上限"><el-input-number v-model="form.max_concurrent" :min="1" :max="1024" style="width:100%" /></el-form-item></el-col>
        </el-row>
        <el-form-item :label="editing ? '重置明文（留空保持不变）' : '自定义 Key 明文（留空自动生成）'">
          <el-input v-model="form.secret" show-password placeholder="16-128 字符，不含空白；管理员可手动指定" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="dialog = false">取消</el-button>
        <el-button size="small" type="primary" @click="submit">{{ editing ? '保存并生成提示词' : '签发' }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="promptDialog" title="Agent 接入提示词" width="720px">
      <el-alert v-if="promptHasKey" type="warning" :closable="false" style="margin-bottom:10px"
        title="提示词含 key 明文，仅本次展示；请立即复制并通过安全渠道交给 Agent。" />
      <el-alert v-else type="info" :closable="false" style="margin-bottom:10px"
        title="未提供明文，提示词中的 key 为占位符；粘贴该 key 的明文可生成完整版本。" />
      <div v-if="!promptHasKey" style="display:flex; gap:8px; margin-bottom:10px">
        <el-input v-model="promptSecret" size="small" show-password placeholder="粘贴该 key 的明文（可选）" />
        <el-button size="small" @click="buildPrompt">生成</el-button>
      </div>
      <el-input v-model="promptText" type="textarea" :rows="18" readonly />
      <template #footer>
        <el-button size="small" @click="promptDialog = false">关闭</el-button>
        <el-button size="small" type="primary" @click="copyPrompt">复制提示词</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { api, query } from '../api.js';
const props = defineProps({ project: String, role: String, refreshKey: Number });
const section = ref('keys');
const keys = ref([]);
const agents = ref([]);
const vendors = ref([]);
const projectOptions = ref([]);
const roomOptions = ref([]);
const dialog = ref(false);
const editing = ref(false);
const promptDialog = ref(false);
const promptText = ref('');
const promptHasKey = ref(false);
const promptSecret = ref('');
const promptKeyId = ref('');
const form = ref(blank());

function blank() {
  return {
    id: '', name: '', vendor_id: 'workbuddy', agent_name: '', domain: 'default',
    projects: [], rooms: [], rate_per_sec: 100, max_concurrent: 8, secret: '',
  };
}

function statusText(s) {
  return { active: '启用', frozen: '冻结', revoked: '吊销' }[s] || s;
}

async function load() {
  keys.value = (await api('GET', '/v1/admin/keys')).items || [];
  agents.value = (await api('GET', '/v1/admin/agents')).items || [];
  projectOptions.value = (await api('GET', '/v1/admin/projects')).items || [];
  vendors.value = (await api('GET', '/v1/admin/vendors')).items || [];
  if (props.project) {
    roomOptions.value = (await api('GET', '/v1/admin/rooms?' + query({ project_id: props.project }))).items || [];
  }
}

function openIssue() {
  editing.value = false;
  form.value = blank();
  form.value.projects = props.project ? [props.project] : [];
  dialog.value = true;
}

function openEdit(row) {
  editing.value = true;
  form.value = {
    id: row.id, name: row.name || '', vendor_id: row.vendor_id, agent_name: row.agent_name,
    domain: row.domain, projects: [...(row.projects || [])], rooms: [...(row.rooms || [])],
    rate_per_sec: row.rate_per_sec, max_concurrent: row.max_concurrent, secret: '',
  };
  dialog.value = true;
}

async function submit() {
  if (!form.value.agent_name) return ElMessage.warning('请填写 Agent 名');
  if (!form.value.projects.length) return ElMessage.warning('请至少选择一个项目');
  if (editing.value) {
    const d = await api('POST', '/v1/admin/key/update', {
      id: form.value.id, name: form.value.name, vendor_id: form.value.vendor_id,
      agent_name: form.value.agent_name, domain: form.value.domain, projects: form.value.projects,
      rooms: form.value.rooms, rate_per_sec: form.value.rate_per_sec,
      max_concurrent: form.value.max_concurrent,
      secret: form.value.secret || undefined, confirm: true,
    });
    dialog.value = false;
    ElMessage.success(d.secret_rotated ? '已保存并重置明文' : '已保存');
    showPrompt(d.prompt, Boolean(d.secret_rotated), form.value.id);
  } else {
    const d = await api('POST', '/v1/admin/keys', {
      name: form.value.name, vendor_id: form.value.vendor_id, agent_name: form.value.agent_name,
      domain: form.value.domain, projects: form.value.projects, rooms: form.value.rooms,
      rate_per_sec: form.value.rate_per_sec, max_concurrent: form.value.max_concurrent,
      secret: form.value.secret || undefined, confirm: true,
    });
    dialog.value = false;
    ElMessage.success('已签发 ' + d.key_id);
    showPrompt(d.prompt, true, d.key_id);
  }
  load();
}

function showPrompt(text, hasKey, keyId) {
  promptText.value = text || '';
  promptHasKey.value = hasKey;
  promptSecret.value = '';
  promptKeyId.value = keyId || '';
  promptDialog.value = true;
}

async function openPrompt(row) {
  const d = await api('POST', '/v1/admin/key/prompt', { id: row.id });
  showPrompt(d.prompt, false, row.id);
}

async function buildPrompt() {
  const d = await api('POST', '/v1/admin/key/prompt', { id: promptKeyId.value, secret: promptSecret.value });
  promptText.value = d.prompt;
  promptHasKey.value = d.key_included;
  if (d.key_included) ElMessage.success('已生成含明文的提示词');
}

async function copyPrompt() {
  try {
    await navigator.clipboard.writeText(promptText.value);
    ElMessage.success('提示词已复制');
  } catch {
    ElMessage.warning('复制失败，请手动全选复制');
  }
}

async function change(row, status) {
  if (status === 'revoked') {
    await ElMessageBox.confirm('吊销后该 key 立即失效且不可恢复，确认继续？', '危险操作', { type: 'warning' });
  }
  await api('POST', '/v1/admin/key/status', { id: row.id, status, confirm: true });
  ElMessage.success('已更新');
  load();
}

async function toggle(row) {
  await ElMessageBox.confirm('确认调整通道投递状态？', '提示', { type: 'warning' });
  await api('POST', '/v1/admin/channel', { agent: row.name, paused: !row.paused, confirm: true });
  load();
}

watch(() => [props.refreshKey, section.value, props.project], load, { immediate: true });
</script>
