import { createApp } from 'vue';
import './style.css';

const view = new URLSearchParams(location.search).get('view');
document.documentElement.dataset.view = view ?? 'main';
const component = view === 'pin' ? import('./Pin.vue')
  : view === 'capture' ? import('./Capture.vue')
  : import('./App.vue');
component.then(({ default: root }) => createApp(root).mount('#app'));

