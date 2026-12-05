<template>
  <div>
    <div style="margin-bottom:12px">
      <el-button type="primary" size="small" :disabled="role !== 'admin'" @click="open('create')">新建项目</el-button>
      <span class="hint">
        <template v-if="project">当前显示「{{ project }}」的配置；全部项目请回「项目管理」列表查看。</template>
        <template v-else>文件夹是存储身份，修改属重大变更；旧标识最多保留 {{ maxOld }} 个。</template>
        所有变更必须先做前置检查，且一次性生效。
      </span>
    </div>
    <el-table :data="shown" size="small" border max-height="540">
      <el-table-column prop="folder" label="文件夹" width="150" />
      <el-table-column prop="name" label="项目名称" width="150" />
      <el-table-column label="别名"><template #default="{ row }">{{ (row.aliases || []).join(', ') || '—' }}</template></el-table-column>
      <el-table-column label="旧标识"><template #default="{ row }">{{ (row.old_names || []).join(', ') || '—' }}</template></el-table-column>
      <el-table-column label="操作" width="280">
        <template #default="{ row }">
          <el-button size="small" :disabled="role !== 'admin'" @click="open('rename', row)">改名</el-button>
          <el-button size="small" :disabled="role !== 'admin'" @click="open('alias', row)">改别名</el-button>
          <el-button size="small" :disabled="role !== 'admin'" @click="open('folder', row)">改文件夹</el-button>
          <el-button size="small" type="danger" :disabled="role !== 'admin'" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="dialog" :title="title" width="520px">
      <el-alert v-if="mode === 'folder'" type="warning" :closable="false" style="margin-bottom:12px"
        title="重大变更：将迁移消息归档与公共记忆目录，并更新 key 授权；请单独执行。" />
      <el-form label-position="top">
        <el-form-item v-if="mode === 'create' || mode === 'folder'" :label="mode === 'folder' ? '新文件夹' : '文件夹'">
          <el-input v-model="form.folder" />
        </el-form-item>
        <el-form-item v-if="mode !== 'alias' && mode !== 'folder'" label="项目名称">
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item v-if="mode === 'create' || mode === 'alias'" label="别名（逗号分隔）">
          <el-input v-model="form.aliases" />
        </el-form-item>
        <template v-if="mode === 'folder'">
          <el-form-item label="变更原因"><el-input v-model="form.reason" /></el-form-item>
          <el-form-item label="确认重大变更"><el-input v-model="form.majorConfirm" placeholder="请输入：重大变更" /></el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button size="small" @click="dialog = false">取消</el-button>
        <el-button size="small" type="primary" @click="submit">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { api } from '../api.js';
const props = defineProps({ project: String, role: String, refreshKey: Number });
const emit = defineEmits(['enter', 'manage']);
const items = ref([]);
const maxOld = ref(3);
// shown 在项目内视图里聚焦当前项目；项目管理列表页则展示全部。
const shown = computed(() => (props.project ? items.value.filter((p) => p.folder === props.project) : items.value));
const dialog = ref(false);
const mode = ref('create');
const current = ref('');
const form = ref({ folder: '', name: '', aliases: '', reason: '', majorConfirm: '' });
const title = computed(() => ({ create: '新建项目', rename: '修改项目名称', alias: '修改项目别名', folder: '修改项目文件夹（重大变更）' }[mode.value]));

async function load() {
  const d = await api('GET', '/v1/admin/projects');
  items.value = d.items || [];
  maxOld.value = d.max_old_names || 3;
}
function open(nextMode, row) {
  mode.value = nextMode;
  current.value = row ? row.folder : '';
  form.value = {
    folder: row ? row.folder : '',
    name: row ? row.name : '',
    aliases: row ? (row.aliases || []).join(', ') : '',
    reason: '', majorConfirm: '',
  };
  dialog.value = true;
}
function aliasList() {
  return String(form.value.aliases || '').split(',').map((s) => s.trim()).filter(Boolean);
}
async function prepare(action, payload) {
  const d = await api('POST', '/v1/admin/project/change/prepare', {
    action, identifier: payload.identifier || payload.folder,
    folder: payload.folder, name: payload.name, aliases: payload.aliases,
  });
  return d.ticket.ticket_id;
}
async function submit() {
  let action = mode.value;
  let endpoint = '/v1/admin/projects';
  let payload;
  if (action === 'create') {
    payload = { folder: form.value.folder, name: form.value.name, aliases: aliasList() };
  } else if (action === 'rename') {
    endpoint = '/v1/admin/project/rename';
    payload = { identifier: current.value, name: form.value.name };
  } else if (action === 'alias') {
    endpoint = '/v1/admin/project/aliases';
    payload = { identifier: current.value, aliases: aliasList() };
  } else {
    endpoint = '/v1/admin/project/folder';
    payload = { identifier: current.value, folder: form.value.folder, reason: form.value.reason, major_confirm: form.value.majorConfirm };
  }
  const ticketId = await prepare(action, payload);
  await api('POST', endpoint, { ...payload, ticket_id: ticketId, confirm: true });
  dialog.value = false;
  ElMessage.success('已保存');
  load();
}
async function remove(row) {
  await ElMessageBox.confirm('确认删除项目？数据将移入回收目录。', '重大变更', { type: 'warning' });
  const ticketId = await prepare('delete', { identifier: row.folder });
  await api('POST', '/v1/admin/project/delete', { identifier: row.folder, ticket_id: ticketId, confirm: true });
  ElMessage.success('已删除');
  // 删掉当前项目后回到项目列表，避免停留在已不存在的项目上。
  if (props.project === row.folder) {
    emit('enter', '');
    return;
  }
  load();
}
watch(() => props.refreshKey, load, { immediate: true });
</script>
