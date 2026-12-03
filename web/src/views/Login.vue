<template>
  <div class="login-wrap">
    <el-card class="login-card" shadow="always">
      <h1>channelgo 协作总线</h1>
      <p class="login-sub">操控台登录 · 三档角色最小权限</p>
      <el-form label-position="top" @submit.prevent="submit">
        <el-form-item label="角色">
          <el-select v-model="user" style="width: 100%">
            <el-option label="只读" value="readonly" />
            <el-option label="运维" value="ops" />
            <el-option label="管理员" value="admin" />
          </el-select>
        </el-form-item>
        <el-form-item label="口令">
          <el-input v-model="password" type="password" show-password />
        </el-form-item>
        <el-alert v-if="error" :title="error" type="error" show-icon />
        <el-button type="primary" native-type="submit" style="width: 100%; margin-top: 12px" :loading="loading">登录</el-button>
      </el-form>
      <p class="hint">登录凭证仅用于管理 API，不可用于 Agent 接入。</p>
    </el-card>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue';
import { api, setSession } from '../api.js';

const passwords = { readonly: 'channelgo-readonly', ops: 'channelgo-ops', admin: 'channelgo-admin' };
const user = ref(localStorage.getItem('channelgo_role') || 'readonly');
const password = ref(passwords[user.value]);
const error = ref('');
const loading = ref(false);

watch(user, (v) => { password.value = passwords[v]; });

async function submit() {
  error.value = '';
  loading.value = true;
  try {
    const data = await api('POST', '/v1/admin/login', { user: user.value, password: password.value });
    setSession(data.token, data.role);
    window.location.href = '/';
  } catch (err) {
    error.value = err.code + ': ' + err.message;
  } finally {
    loading.value = false;
  }
}
</script>
