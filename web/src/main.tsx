import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import '@fontsource-variable/inter'
import '@fontsource-variable/sora'
import '@fontsource-variable/jetbrains-mono'
import './daisy.css'
import './index.css'
import App from './App.tsx'
import { analyticsEnabled, initAnalytics } from './analytics'
import { rememberArrival } from './attribution'
import { onPreloadError } from './chunkReload'

window.addEventListener('vite:preloadError', onPreloadError)

initAnalytics()
rememberArrival(analyticsEnabled())

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
