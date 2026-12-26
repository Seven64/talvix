// Liest Barcodes aus Bildern, vollständig im Browser: Kein Bild verlässt das Gerät.
// Wird erst beim ersten Scannen geladen, denn das Modul ist rund 1 MB groß.
import { prepareZXingModule, readBarcodes, type ReaderOptions } from 'zxing-wasm/reader'
import wasmUrl from 'zxing-wasm/reader/zxing_reader.wasm?url'

// Ohne diese Angabe lüde die Bibliothek das Modul von einem fremden Server.
prepareZXingModule({ overrides: { locateFile: () => wasmUrl } })

// Bewusst ohne Codabar und kurze ITF-Codes: Sie haben keine Prüfziffer und werden leicht falsch gelesen.
const OPTIONS: ReaderOptions = {
  formats: ['EANUPC', 'Code128', 'Code39', 'Code93', 'ITF14', 'DataBar', 'QRCode', 'DataMatrix', 'PDF417'],
  maxNumberOfSymbols: 1,
}

/** Inhalt des ersten lesbaren Codes, sonst null */
export async function decode(image: ImageData | Blob): Promise<string | null> {
  const [found] = await readBarcodes(image, OPTIONS)
  return found?.isValid ? found.text.trim() || null : null
}
