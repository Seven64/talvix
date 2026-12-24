// Texte des Hauptprozesses: Anwendungsmenü, Update-Hinweis, Fehler.
// Die Sprache meldet der Renderer über app:setLanguage; bis dahin gilt Deutsch wie dort.
const de = {
  file: 'Datei',
  quit: 'Beenden',
  edit: 'Bearbeiten',
  undo: 'Rückgängig',
  redo: 'Wiederholen',
  cut: 'Ausschneiden',
  copy: 'Kopieren',
  paste: 'Einfügen',
  delete: 'Löschen',
  selectAll: 'Alles auswählen',
  view: 'Ansicht',
  reload: 'Neu laden',
  forceReload: 'Ohne Cache neu laden',
  devTools: 'Entwicklerwerkzeuge',
  resetZoom: 'Originalgröße',
  zoomIn: 'Vergrößern',
  zoomOut: 'Verkleinern',
  fullscreen: 'Vollbild',
  window: 'Fenster',
  minimize: 'Minimieren',
  close: 'Schließen',
  updateTitle: 'Update bereit',
  updateBody: '{appName} {version} wurde geladen und wird beim Beenden installiert.',
  noEncryption: 'Verschlüsselung nicht verfügbar',
  unsavedTitle: 'Nicht gesicherte Eingaben',
  unsavedText: 'Es gibt nicht gesicherte Eingaben. Beim Verlassen gehen sie verloren.',
  stay: 'Weiter bearbeiten',
  discard: 'Verwerfen',
}

type Key = keyof typeof de

const en: Record<Key, string> = {
  file: 'File',
  quit: 'Exit',
  edit: 'Edit',
  undo: 'Undo',
  redo: 'Redo',
  cut: 'Cut',
  copy: 'Copy',
  paste: 'Paste',
  delete: 'Delete',
  selectAll: 'Select All',
  view: 'View',
  reload: 'Reload',
  forceReload: 'Force Reload',
  devTools: 'Developer Tools',
  resetZoom: 'Actual Size',
  zoomIn: 'Zoom In',
  zoomOut: 'Zoom Out',
  fullscreen: 'Full Screen',
  window: 'Window',
  minimize: 'Minimize',
  close: 'Close',
  updateTitle: 'Update ready',
  updateBody: '{appName} {version} has been downloaded and will be installed on exit.',
  noEncryption: 'Encryption not available',
  unsavedTitle: 'Unsaved entries',
  unsavedText: 'There are unsaved entries. They will be lost if you leave.',
  stay: 'Keep editing',
  discard: 'Discard',
}

const dictionary = { de, en }
let language: keyof typeof dictionary = 'de'

/** Übernimmt nur bekannte Sprachen; true bei Änderung. */
export function setLanguage(next: unknown): boolean {
  if ((next !== 'de' && next !== 'en') || next === language) return false
  language = next
  return true
}

export const t = (key: Key): string => dictionary[language][key]
