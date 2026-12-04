<template>
  <div>
    <div style="margin-bottom:12px; display:flex; gap:8px; align-items:center; flex-wrap:wrap">
      <el-button type="primary" size="small" :disabled="role === 'readonly'" @click="openCreate">新建房间</el-button>
      <el-button size="small" :disabled="!selected" @click="openEdit">房间设置</el-button>
      <span class="hint">房间 ID 即消息的 session_id；Agent 用同一个 session_id 进入同一间房。</span>
    </div>

    <el-table :data="items" size="small" border max-height="420" highlight-current-row @row-click="openRoom">
      <el-table-column prop="id" label="房间 ID" width="160" />
      <el-table-column prop="name" label="名称" width="140" />
      <el-table-column prop="topic" label="主题" />
      <el-table-column label="消息" width="80"><template #default="{ row }">{{ row.count || 0 }}</template></el-table-column>
      <el-table-column label="参与 Agent" width="200"><template #default="{ row }">{{ (row.agents || []).join(', ') || '—' }}</template></el-table-column>
      <el-table-column label="最近活跃" width="180"><template #default="{ row }">{{ row.last_at || '—' }}</template></el-table-column>
      <el-table-column label="状态" width="90">
        <template #default="{ row }"><el-tag size="small" :type="row.archived_at ? 'info' : (row.auto ? 'warning' : 'success')">{{ row.archived_at ? '已归档' : (row.auto ? '自动登记' : '正常') }}</el-tag></template>
      </el-table-column>
      <el-table-column label="操作" width="150">
        <template #default="{ row }">
          <el-button size="small" @click.stop="openRoom(row)">进入</el-button>
          <el-button size="small" @click.stop="copy(row.id)">复制 ID</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-drawer v-model="drawer" :title="current ? current.name + '（' + current.id + '）' : '房间'" size="46%">
      <div v-if="current" style="display:flex; flex-direction:column; gap:10px">
        <div class="hint">主题：{{ current.topic || '—' }}｜消息 {{ detail.count || 0 }} 条｜最近活跃 {{ current.last_at || '—' }}</div>
        <div class="chat">
          <div v-for="m in detail.items" :key="m.message_id" class="msg">
            <div class="msg-head">
              <span>{{ m.sender?.vendor_id }}/{{ m.sender?.agent_name }} · {{ m.type }} #{{ m.seq }}</span>
              <span>{{ m.accepted_at }}</span>
            </div>
            <div class="msg-body">{{ textOf(m) }}</div>
          </div>
          <el-empty v-if="!(detail.items || []).length" description="这个房间还没有消息" :image-size="70" />
        </div>
        <div style="display:flex; gap:8px">
          <el-input v-model="sayText" placeholder="以人工身份在房间内发言" size="small" />
          <el-button size="small" type="primary" :disabled="role === 'readonly'" @click="say">发送</el-button>
        </div>
      </div>
    </el-drawer>

    <el-dialog v-model="dialog" :title="editing ? '房间设置' : '新建房间'" width="480px">
      <el-form label-position="top">
        <el-form-item label="房间 ID（session_id，创建后不可改）"><el-input v-model="form.id" :disabled="editing" placeholder="例如 design-review" /></el-form-item>
        <el-form-item label="房间名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="主题"><el-input v-model="form.topic" /></el-form-item>
        <el-form-item label="成员 Agent（逗号分隔，可留空）"><el-input v-model="form.members" /></el-form-item>
        <el-form-item v-if="editing" label="归档"><el-switch v-model="form.archived" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="dialog = false">取消</el-button>
        <el-button size="small" type="primary" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { ElMessage } from 'element-plus';
import { api, query } from '../api.js';
const props = defineProps({ project: String, role: String, refreshKey: Number });
const items = ref([]);
const selected = ref('');
const current = ref(null);
const detail = ref({ items: [] });
const drawer = ref(false);
const dialog = ref(false);
const editing = ref(false);
const sayText = ref('');
const form = ref({ id: '', name: '', topic: '', members: '', archived: false });

async function load() {
  if (!props.project) return;
  const d = await api('GET', '/v1/admin/rooms?' + query({ project_id: props.project }));
  items.value = d.items || [];
  const hit = items.value.find((r) => r.id === selected.value);
  current.value = hit || null;
  if (hit && drawer.value) await openRoom(hit);
}

function openCreate() {
  editing.value = false;
  form.value = { id: '', name: '', topic: '', members: '', archived: false };
  dialog.value = true;
}

function openEdit() {
  if (!current.value) return;
  editing.value = true;
  form.value = {
    id: current.value.id, name: current.value.name || '', topic: current.value.topic || '',
    members: (current.value.members || []).join(', '), archived: Boolean(current.value.archived_at),
  };
  dialog.value = true;
}

async function submit() {
  const members = String(form.value.members || '').split(',').map((s) => s.trim()).filter(Boolean);
  if (editing.value) {
    await api('POST', '/v1/admin/room/update', {
      project_id: props.project, id: form.value.id, name: form.value.name, topic: form.value.topic,
      members, archived: form.value.archived, confirm: true,
    });
  } else {
    await api('POST', '/v1/admin/rooms', {
      project_id: props.project, id: String(form.value.id || '').trim(), name: form.value.name,
      topic: form.value.topic, members, confirm: true,
    });
    selected.value = String(form.value.id || '').trim();
  }
  dialog.value = false;
  ElMessage.success('已保存');
  load();
}

async function openRoom(row) {
  selected.value = row.id;
  current.value = row;
  drawer.value = true;
  const d = await api('GET', '/v1/admin/room?' + query({ project_id: props.project, room_id: row.id, limit: 200 }));
  detail.value = d;
}

async function say() {
  if (!sayText.value.trim()) return ElMessage.warning('请输入内容');
  await api('POST', '/v1/admin/say', {
    project_id: props.project, session_id: selected.value, text: sayText.value, confirm: true,
  });
  sayText.value = '';
  openRoom({ ...current.value, id: selected.value });
}

function textOf(m) {
  const p = m.payload || {};
  return p.text || p.message || JSON.stringify(p);
}

async function copy(value) {
  try {
    await navigator.clipboard.writeText(value);
    ElMessage.success('已复制 ' + value);
  } catch {
    ElMessage.warning('复制失败，请手动选择：' + value);
  }
}

watch(() => [props.project, props.refreshKey], load, { immediate: true });
</script>
