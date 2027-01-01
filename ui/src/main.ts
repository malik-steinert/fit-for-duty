import '@fontsource-variable/figtree/wght.css'
import { createApp } from 'vue'
import App from './App.vue'
import { startLanguage } from './i18n'
import './style.css'

startLanguage()
createApp(App).mount('#app')
