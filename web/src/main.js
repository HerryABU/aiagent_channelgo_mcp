import { createApp } from 'vue';
import ElementPlus from 'element-plus';
import 'element-plus/dist/index.css';
import App from './App.vue';
import { token } from './api.js';
import './styles.css';

if (!token()) {
  window.location.href = '/login';
} else {
  createApp(App).use(ElementPlus).mount('#app');
}
