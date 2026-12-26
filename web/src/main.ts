import { mount } from 'svelte'
import App from './App.svelte'
import './app.css'

const target = document.getElementById('app')
if (!target) throw new Error('#app fehlt')
mount(App, { target })

if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  // Ohne Service Worker läuft die App weiter, nur nicht offline.
  navigator.serviceWorker.register('/sw.js').catch((err: unknown) => console.warn('Service Worker:', err))
}
