// Einziges Icon-Set: 24er-Raster, Strichstärke 1.75, Farbe vom umgebenden Text.
// Rein dekorativ (aria-hidden): Der Name der Aktion steht immer im Text oder aria-label.
import React from 'react'

const PATHS = {
  back: 'M10 6l-6 6 6 6M4 12h16',
  exit: 'M14 4h5v16h-5M10 8l-4 4 4 4M6 12h9',
  close: 'M6 6l12 12M18 6L6 18',
  cancel: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M5.6 5.6l12.8 12.8',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  save: 'M5 4h11l3 3v13H5zM8 4v5h7V4M8 20v-6h8v6',
  print: 'M7 9V4h10v5M7 17H4V9h16v8h-3M7 14h10v6H7z',
  help: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M9.5 9.5a2.5 2.5 0 1 1 3.6 2.2c-.7.4-1.1.9-1.1 1.8M12 16.6v.1',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
  sidebar: 'M4 5h16v14H4zM9.5 5v14',
  search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14M16 16l4.5 4.5',
  plus: 'M12 5v14M5 12h14',
  edit: 'M5 19l1-4L16 5l3 3L9 18zM14 7l3 3',
  trash: 'M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13',
  undo: 'M8 5L4 9l4 4M4 9h10a5 5 0 0 1 0 10H9',
  refresh: 'M19 5v5h-5M19 10a7.5 7.5 0 1 0 .5 4',
  copy: 'M9 9h11v11H9zM5 15H4V4h11v1',
  download: 'M12 4v11M7.5 11l4.5 4.5 4.5-4.5M5 20h14',
  filter: 'M4 6h16M7 12h10M10 18h4',
  lock: 'M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 0 1 7 0v3',
  calendar: 'M4 6h16v14H4zM4 10h16M8 3.5v4M16 3.5v4',
  star: 'M12 4l2.4 5 5.6.8-4 3.9.9 5.5-4.9-2.6-4.9 2.6.9-5.5-4-3.9 5.6-.8z',
  'chevron-right': 'M9.5 6l6 6-6 6',
  'chevron-down': 'M6 9.5l6 6 6-6',
  'arrow-up': 'M12 19V5M6.5 10.5L12 5l5.5 5.5',
  'arrow-down': 'M12 5v14M6.5 13.5L12 19l5.5-5.5',
  columns: 'M4 5h16v14H4zM9.5 5v14M14.5 5v14',
  sort: 'M8 5v14M4.5 15.5L8 19l3.5-3.5M16 19V5M12.5 8.5L16 5l3.5 3.5',
  sum: 'M17 7V5H7l6 7-6 7h10v-2',
  layout: 'M4 5h16v14H4zM4 10h16M10 10v9',
  block: 'M4 8V4h4M16 4h4v4M20 16v4h-4M8 20H4v-4M9 9h6v6H9z',
  info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M12 11v5.5M12 7.6v.1',
  warning: 'M12 4l9 16H3zM12 10v4.5M12 17.2v.1',
  error: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M12 7v6M12 16.4v.1',
  more: 'M12 4.4a.6.6 0 1 0 0 1.2.6.6 0 0 0 0-1.2M12 11.4a.6.6 0 1 0 0 1.2.6.6 0 0 0 0-1.2M12 18.4a.6.6 0 1 0 0 1.2.6.6 0 0 0 0-1.2',
  circle: 'M12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10',
  play: 'M8 5l11 7-11 7z',
  scan: 'M4 8V5h3M17 5h3v3M20 16v3h-3M7 19H4v-3M8 9v6M12 9v6M16 9v6',
  light: 'M13 3L6 13.5h5L10 21l7-10.5h-5z',
  flow: 'M6 4v16M6 8h8M6 16h8M17 5.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5M17 13.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5',
} as const

export type IconName = keyof typeof PATHS

export const Icon: React.FC<{ name: IconName; size?: number; filled?: boolean }> = ({ name, size = 16, filled }) => (
  <svg
    className="sap-icon"
    width={size}
    height={size}
    viewBox="0 0 24 24"
    fill={filled ? 'currentColor' : 'none'}
    stroke="currentColor"
    strokeWidth={1.75}
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
    focusable="false"
  >
    <path d={PATHS[name]} />
  </svg>
)
