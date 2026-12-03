<template>
  <div>
    <div style="margin-bottom:12px">
      <el-button type="primary" size="small" :disabled="role !== 'admin'" @click="openCreate">新建项目</el-button>
      <span class="hint">文件夹是存储身份不可改；名称与别名可改，旧标识最多保留 {{ maxOld }} 个。</span>
    </div>
    <el-table :data="items" size="small" border max-height="540">
      <el-table-column prop="folder" label="文件夹" width="150" />
      <el-table-column prop="name" label="项目名称" width="160" />
      <el-table-column label="别名"><template #default="{ row }">{{ (row.aliases || []).join(', ') || '—' }}</template></el-table-column>
      <el-table-column label="旧标识"><template #default="{ row }">{{ (row.old_names || []).join(', ') || '—' }}</template></el-table-column>
      <el-table-column label="操作" width="180">
        <template #default="{ row }">
          <el-button size="small" :disabled="role !== 'admin'" @click="openRename(row)">改名</el-button>
          <el-button size="small" :disabled="role !== 'admin'" @click="openAlias(row)">改别名</el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="dialog" :title="dialogTitle" width="460px">
      <el-form label-position="top">
        <el-form-item v-if="mode === 'create'" label="文件夹">
          <el-input v-model="form.folder" placeholder="如 project-a" />
        </el-form-item>
        <el-form-item :label="mode === 'rename' ? '新名称' : '项目名称（新建时填写）'">
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item v-if="mode !== 'rename'" label="别名（逗号分隔）">
          <el-input v-model="form.aliases" />
        </el-form-item>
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
import { ElMessage } from 'element-plus';
import { api } from '../api.js';
const props = defineProps({ project: String, role: String, refreshKey: Number });
const items = ref([]);
const maxOld = ref(3);
const dialog = ref(false);
const mode = ref('create');
const current = ref('');
const form = ref({ folder: '', name: '', aliases: '' });
const dialogTitle = computed(() => ({ create: '新建项目', rename: '修改项目名称', alias: '修改项目别名' }[mode.value]));

async function load() {
  const d = await api('GET', '/v1/admin/projects');
  items.value = d.items || [];
  maxOld.value = d.max_old_names || 3;
}
function openCreate() {
  mode.value = 'create';
  form.value = { folder: '', name: '', aliases: '' };
  dialog.value = true;
}
function openRename(row) {
  mode.value = 'rename'; current.value = row.folder;
  form.value = { folder: row.folder, name: row.name, aliases: '' };
  dialog.value = true;
}
function openAlias(row) {
  mode.value = 'alias'; current.value = row.folder;
  form.value = { folder: row.folder, name: row.name, aliases: (row.aliases || []).join(', ') };
  dialog.value = true;
}
async function submit() {
  const aliases = String(form.value.aliases || '').split(',').map((s) => s.trim()).filter(Boolean);
  if (mode.value === 'create') {
    await api('POST', '/v1/admin/projects', { folder: form.value.folder, name: form.value.name, aliases, confirm: true });
  } else if (mode.value === 'rename') {
    await api('POST', '/v1/admin/project/rename', { identifier: current.value, name: form.value.name, confirm: true });
  } else {
    await api('POST', '/v1/admin/project/aliases', { identifier: current.value, aliases, confirm: true });
  }
  dialog.value = false;
  ElMessage.success('已保存');
  load();
}
watch(() => props.refreshKey, load, { immediate: true });
</script>
