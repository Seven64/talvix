import { app } from 'electron'

// Im installierten Programm nie Dev-Modus — sonst lädt es localhost:5173.
export const isDev = !app.isPackaged && (process.env.NODE_ENV === 'development' || process.argv.includes('--dev'))
