<template>
  <div>
    <el-alert title="系统日志、审计、违规与消息事件合并显示；重复启动程序会附加到同一窗口。" type="info" :closable="false" style="margin-bottom:12px" />
    <el-table :data="items" size="small" border max-height="560">
      <el-table-column prop="at" label="时间" width="190" />
      <el-table-column prop="level" label="级别" width="80">
        <template #default="{ row }"><el-tag :type="row.level === 'warn' ? 'danger' : 'info'" size="small">{{ row.level }}</el-tag></template>
      </el-table-column>
      <el-table-column prop="source" label="来源" width="180" />
      <el-table-column prop="message" label="内容" />
    </el-table>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { api, query } from '../api.js';
const props = defineProps({ project: String, refreshKey: Number });
const items = ref([]);
async function load() {
  try {
    const d = await api('GET', '/v1/admin/logs?' + query({ project_id: props.project, limit: 200 }));
    items.value = d.items || [];
  } catch { items.value = []; }
}
watch(() => props.refreshKey, load, { immediate: true });
</script>
