<template>
  <div>
    <el-radio-group v-model="section" size="small" style="margin-bottom:12px">
      <el-radio-button value="memory">公共记忆</el-radio-button>
      <el-radio-button value="conflicts">冲突裁决</el-radio-button>
      <el-radio-button value="discipline">协作纪律</el-radio-button>
    </el-radio-group>

    <el-table v-if="section === 'memory'" :data="entries" size="small" border max-height="540">
      <el-table-column prop="file" label="分片文件" />
      <el-table-column prop="project_id" label="项目" width="120" />
      <el-table-column label="条目数" width="90"><template #default="{ row }">{{ (row.facts || []).length }}</template></el-table-column>
      <el-table-column label="操作" width="90"><template #default="{ row }"><el-button size="small" @click="show(row)">查看</el-button></template></el-table-column>
    </el-table>

    <el-table v-else-if="section === 'conflicts'" :data="conflicts" size="small" border max-height="540">
      <el-table-column prop="id" label="ID" width="150" />
      <el-table-column prop="fact_id" label="条目" width="150" />
      <el-table-column prop="status" label="状态" width="100" />
      <el-table-column label="双方版本"><template #default="{ row }"><pre>A: {{ row.current?.content }}\nB: {{ row.incoming?.content }}</pre></template></el-table-column>
      <el-table-column label="处置" width="180">
        <template #default="{ row }">
          <el-button v-for="d in ['A','B','freeze']" :key="d" size="small" :disabled="role !== 'admin'" @click="decide(row, d)">{{ d }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div v-else>
      <el-alert :title="report.passed ? '纪律校验通过' : '纪律校验未通过'" :type="report.passed ? 'success' : 'error'" :closable="false" style="margin-bottom:12px" />
      <el-table :data="report.issues || []" size="small" border max-height="500">
        <el-table-column prop="kind" label="类型" width="200" />
        <el-table-column prop="target" label="对象" />
        <el-table-column prop="detail" label="说明" />
      </el-table>
    </div>

    <el-dialog v-model="detailVisible" title="记忆分片" width="700px">
      <pre>{{ JSON.stringify(detail, null, 2) }}</pre>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { api, query } from '../api.js';
const props = defineProps({ project: String, role: String, refreshKey: Number });
const section = ref('memory');
const entries = ref([]);
const conflicts = ref([]);
const report = ref({ passed: true, issues: [] });
const detailVisible = ref(false);
const detail = ref(null);

async function load() {
  entries.value = (await api('GET', '/v1/admin/memory?' + query({ project_id: props.project }))).items || [];
  conflicts.value = (await api('GET', '/v1/admin/conflicts?' + query({ project_id: props.project }))).items || [];
  report.value = await api('GET', '/v1/admin/discipline');
}
async function show(row) {
  detail.value = await api('GET', '/v1/admin/memory/entry?' + query({ project_id: props.project, file: row.file }));
  detailVisible.value = true;
}
async function decide(row, decision) {
  const reason = await ElMessageBox.prompt('裁决理由', '提示', { inputPattern: /\S+/, inputErrorMessage: '请填写理由' });
  await api('POST', '/v1/admin/conflicts/decide', {
    project_id: props.project, conflict_id: row.id, decision,
    reason: reason.value, commit: 'manual-' + Date.now(), confirm: true,
  });
  ElMessage.success('已裁决'); load();
}
watch(() => [props.refreshKey, section.value], load, { immediate: true });
</script>
