// Renderer process entry point
import React from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import './styles/grid.css' // nach App: ergänzt die Tabellenregeln aus sap.css
import './styles/phone.css' // zuletzt: passt alle anderen an kleine Fenster an

// Electron API type declaration
declare global {
  interface Window {
    electronAPI?: {
      getVersion: () => Promise<string>
      getPlatform: () => Promise<string>
      setLanguage: (language: 'de' | 'en') => Promise<void>
      confirmsUnload?: boolean
    }
  }
}

// Global error boundary for uncaught errors
const rootElement = document.getElementById('root')
if (!rootElement) {
  throw new Error('Root element not found')
}

const root = createRoot(rootElement)

root.render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
)

// Handle unhandled promise rejections
window.addEventListener('unhandledrejection', (event) => {
  console.error('Unhandled promise rejection:', event.reason)
  event.preventDefault()
})

// Handle uncaught errors
window.addEventListener('error', (event) => {
  console.error('Uncaught error:', event.error)
})

