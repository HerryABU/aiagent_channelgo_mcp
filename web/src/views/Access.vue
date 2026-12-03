<template>
  <div>
    <el-radio-group v-model="section" size="small" style="margin-bottom:12px">
      <el-radio-button value="keys">接入与 Key</el-radio-button>
      <el-radio-button value="channels">通道与域</el-radio-button>
    </el-radio-group>
    <el-table v-if="section === 'keys'" :data="keys" size="small" border max-height="540">
      <el-table-column prop="id" label="ID" width="150" />
      <el-table-column prop="vendor_id" label="厂商" width="120" />
      <el-table-column prop="agent_name" label="Agent" width="130" />
      <el-table-column prop="domain" label="域" width="100" />
      <el-table-column prop="masked" label="Key" width="100" />
      <el-table-column label="连接"><template #default="{ row }"><el-tag :type="row.connected ? 'success' : 'warning'" size="small">{{ row.connected ? '在线' : '离线' }}</el-tag></template></el-table-column>
      <el-table-column label="操作" width="180">
        <template #default="{ row }">
          <el-button size="small" :disabled="role === 'readonly'" @click="change(row, 'frozen')">冻结</el-button>
          <el-button size="small" type="danger" :disabled="role === 'readonly'" @click="change(row, 'revoked')">吊销</el-button>
        </template>
      </el-table-column>
    </el-table>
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
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { api } from '../api.js';
const props = defineProps({ role: String, refreshKey: Number });
const section = ref('keys');
const keys = ref([]);
const agents = ref([]);

async function load() {
  keys.value = (await api('GET', '/v1/admin/keys')).items || [];
  agents.value = (await api('GET', '/v1/admin/agents')).items || [];
}
async function change(row, status) {
  await ElMessageBox.confirm('确认变更 key 状态？', '提示', { type: 'warning' });
  await api('POST', '/v1/admin/key/status', { id: row.id, status, confirm: true });
  ElMessage.success('已更新'); load();
}
async function toggle(row) {
  await ElMessageBox.confirm('确认调整通道投递状态？', '提示', { type: 'warning' });
  await api('POST', '/v1/admin/channel', { agent: row.name, paused: !row.paused, confirm: true });
  load();
}
watch(() => [props.refreshKey, section.value], load, { immediate: true });
</script>
