<template>
  <div>
    <el-radio-group v-model="section" size="small" style="margin-bottom:12px">
      <el-radio-button value="events">实时事件</el-radio-button>
      <el-radio-button value="session">会话视图</el-radio-button>
    </el-radio-group>

    <template v-if="section === 'events'">
      <el-table :data="events" size="small" border max-height="520">
        <el-table-column prop="at" label="时间" width="190" />
        <el-table-column label="类别" width="80"><template #default="{ row }">{{ row.type || '审计' }}</template></el-table-column>
        <el-table-column label="主体" width="170"><template #default="{ row }">{{ row.sender?.vendor_id || row.actor?.vendor_id }}/{{ row.sender?.agent_name || row.actor?.agent_name }}</template></el-table-column>
        <el-table-column prop="session_id" label="会话" width="150" />
        <el-table-column label="内容"><template #default="{ row }"><pre>{{ JSON.stringify(row.payload || row.detail || {}) }}</pre></template></el-table-column>
      </el-table>
    </template>

    <template v-else>
      <div style="display:flex; gap:8px; margin-bottom:12px">
        <el-input v-model="sessionId" placeholder="会话 ID" size="small" />
        <el-input v-model="text" placeholder="以人工身份发言" size="small" />
        <el-input v-model="target" placeholder="目标 agent（可选）" size="small" style="width:180px" />
        <el-button size="small" type="primary" :disabled="role === 'readonly'" @click="say">发送</el-button>
      </div>
      <el-table :data="messages" size="small" border max-height="480">
        <el-table-column prop="accepted_at" label="时间" width="190" />
        <el-table-column label="主体" width="170"><template #default="{ row }">{{ row.principal_type }}/{{ row.sender?.agent_name }}</template></el-table-column>
        <el-table-column prop="type" label="类型" width="120" />
        <el-table-column prop="seq" label="序号" width="70" />
        <el-table-column label="载荷"><template #default="{ row }"><pre>{{ JSON.stringify(row.payload || {}) }}</pre></template></el-table-column>
      </el-table>
    </template>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { ElMessage } from 'element-plus';
import { api, query } from '../api.js';
const props = defineProps({ project: String, role: String, refreshKey: Number });
const section = ref('events');
const sessionId = ref('');
const text = ref('');
const target = ref('');
const events = ref([]);
const messages = ref([]);

async function load() {
  try {
    const d = await api('GET', '/v1/admin/events?' + query({ project_id: props.project, limit: 50 }));
    events.value = [...(d.messages || []), ...(d.audits || [])];
    if (sessionId.value) {
      const s = await api('GET', '/v1/admin/session?' + query({ project_id: props.project, session_id: sessionId.value }));
      messages.value = s.items || [];
    }
  } catch { /* 由全局提示处理 */ }
}
async function say() {
  if (!sessionId.value || !text.value) return ElMessage.warning('请填写会话 ID 与内容');
  await api('POST', '/v1/admin/say', { project_id: props.project, session_id: sessionId.value, text: text.value, target: target.value, confirm: true });
  text.value = '';
  load();
}
watch(() => [props.refreshKey, section.value], load, { immediate: true });
</script>
