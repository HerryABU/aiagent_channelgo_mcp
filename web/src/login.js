import { createApp } from 'vue';
import ElementPlus from 'element-plus';
import 'element-plus/dist/index.css';
import Login from './views/Login.vue';
import './styles.css';

createApp(Login).use(ElementPlus).mount('#app');
