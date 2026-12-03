<template>
  <div>
    <el-radio-group v-model="section" size="small" style="margin-bottom:12px">
      <el-radio-button value="audit">审计查询</el-radio-button>
      <el-radio-button value="replay">会话回放</el-radio-button>
      <el-radio-button value="actions">行动时间线</el-radio-button>
    </el-radio-group>

    <el-table v-if="section === 'audit'" :data="audits" size="small" border max-height="540">
      <el-table-column prop="at" label="时间" width="190" />
      <el-table-column prop="action" label="动作" width="160" />
      <el-table-column label="主体" width="170"><template #default="{ row }">{{ row.actor?.vendor_id }}/{{ row.actor?.agent_name }}</template></el-table-column>
      <el-table-column label="详情"><template #default="{ row }"><pre>{{ JSON.stringify(row.detail || {}) }}</pre></template></el-table-column>
    </el-table>

    <template v-else-if="section === 'replay'">
      <div style="display:flex; gap:8px; margin-bottom:12px">
        <el-input v-model="sessionId" placeholder="会话 ID" size="small" />
        <el-button size="small" type="primary" @click="replay">回放</el-button>
      </div>
      <el-table :data="replayItems" size="small" border max-height="500">
        <el-table-column prop="accepted_at" label="时间" width="190" />
        <el-table-column prop="type" label="类型" width="120" />
        <el-table-column prop="seq" label="序号" width="70" />
        <el-table-column label="主体" width="170"><template #default="{ row }">{{ row.principal_type }}/{{ row.sender?.agent_name }}</template></el-table-column>
        <el-table-column label="载荷"><template #default="{ row }"><pre>{{ JSON.stringify(row.payload || {}) }}</pre></template></el-table-column>
      </el-table>
    </template>

    <el-table v-else :data="actions" size="small" border max-height="540">
      <el-table-column prop="accepted_at" label="时间" width="190" />
      <el-table-column label="主体" width="170"><template #default="{ row }">{{ row.sender?.vendor_id }}/{{ row.sender?.agent_name }}</template></el-table-column>
      <el-table-column prop="session_id" label="会话" width="140" />
      <el-table-column label="行动"><template #default="{ row }"><pre>{{ JSON.stringify(row.payload || {}) }}</pre></template></el-table-column>
    </el-table>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { api, query } from '../api.js';
const props = defineProps({ project: String, refreshKey: Number });
const section = ref('audit');
const sessionId = ref('');
const audits = ref([]);
const actions = ref([]);
const replayItems = ref([]);

async function load() {
  audits.value = (await api('GET', '/v1/admin/audit?' + query({ project_id: props.project, limit: 100 }))).items || [];
  actions.value = (await api('GET', '/v1/admin/actions?' + query({ project_id: props.project, limit: 100 }))).items || [];
}
async function replay() {
  if (!sessionId.value) return;
  const d = await api('GET', '/v1/admin/replay?' + query({ project_id: props.project, session_id: sessionId.value }));
  replayItems.value = d.items || [];
}
watch(() => [props.refreshKey, section.value], load, { immediate: true });
</script>
