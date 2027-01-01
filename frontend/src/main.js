import { createApp } from 'vue'

// Global Styles
import './style.css'

// Vuetify
import 'vuetify/styles'
import '@mdi/font/css/materialdesignicons.css'
import { createVuetify } from 'vuetify'
import * as components from 'vuetify/components'
import * as directives from 'vuetify/directives'

// Components
import App from './App.vue'
import { WaitForStartup } from '../wailsjs/go/main/App'

const myTheme = {
  dark: false,
  colors: {
    background: '#004D40', // Prisma signature deep emerald teal
    'on-background': '#1C312D', // Ensures Vuetify .text-medium-emphasis stays dark & legible inside white cards
    surface: '#FFFFFF',
    'on-surface': '#1C312D',
    'surface-light': '#F4F8F7',
    'surface-variant': '#00382F',
    'on-surface-variant': '#FFFFFF',
    primary: '#00796B',
    secondary: '#004D40',
    success: '#2E7D32',
    warning: '#EF6C00',
    error: '#C62828',
    info: '#1565C0',
  },
}

const vuetify = createVuetify({
  components,
  directives,
  theme: {
    defaultTheme: 'myTheme',
    themes: {
      myTheme,
    },
  },
  defaults: {
    VCard: {
      rounded: 'lg',
    },
    VBtn: {
      rounded: 'lg',
    },
  },
  icons: {
    defaultSet: 'mdi',
  },
})

async function startFrontend() {
  if (await WaitForStartup()) {
    createApp(App).use(vuetify).mount('#app')
  }
}

startFrontend().catch(error => console.error('Could not start the Prisma interface:', error))
