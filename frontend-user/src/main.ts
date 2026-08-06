import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import './styles.css'
import './styles/organization.css'
import { initializeTheme } from './composables/useTheme'

initializeTheme()
createApp(App).use(createPinia()).use(router).mount('#app')
