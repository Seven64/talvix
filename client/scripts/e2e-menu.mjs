// Spielt jeden Menüeintrag in der laufenden App durch (aufgerufen von e2e-electron.mjs).
// Legt Daten an: nur gegen eine Testdatenbank verwenden.
// on(gruppe): material, orders, logistics, finance, users, language — begrenzt den Lauf auf geänderte Abläufe.
// shellTests (Gruppe shell) prüft Befehlsfeld, Modi, Tasten, Hilfe und Favoriten und sichert nichts.

export async function shellTests({ js, until, press, check, shot, fill }) {
  const q = JSON.stringify
  const command = async (text) => { await fill('#command-field', text); await press('Enter', 13) }
  const tabs = (n) => until(`document.querySelectorAll('.sap-tab').length === ${n} && !document.querySelector('.sap-commandrow [role=status]')`)
  const current = (code) => until(`document.querySelector('.sap-tab[data-active="true"], .sap-tab[aria-selected="true"], .sap-tab-active')?.innerText.includes(${q(code)})`)
  const dialog = `document.querySelector('[role=dialog]')`
  const noDialog = () => until(`!${dialog}`)

  check('Katalog füllt den Baum', await until(`document.querySelectorAll('.sap-tree-leaf').length > 10`))
  check('Favoriten aus dem Katalog', await js(`document.querySelectorAll('.sap-fav-tile').length > 0`))

  await command('/ome21n'); check('/oCODE öffnet einen Modus', await tabs(1))
  await fill('#fld-partner', 'x')
  check('ungesicherter Modus ist markiert', await until(`!!document.querySelector('.sap-tab-unsaved')`))
  await js(`document.getElementById('fld-partner').focus()`); await press('F1', 112)
  check('F1 beschreibt das Feld', await until(`${dialog}?.innerText.includes('partner')`)); await shot('F1-Feld')
  await press('Escape', 27); await noDialog()
  await command('/ommbe'); check('zweiter Modus', await tabs(2))
  await press('1', 49, 1); check('Alt+1 wechselt', await current('ME21N'))
  await press('Tab', 9, 2); check('Strg+Tab wechselt', await current('MMBE'))
  await press('F8', 119)
  check('F8 führt aus', await until(`!document.querySelector('.sap-commandrow [role=status]') && document.querySelectorAll('.sap-table tbody tr').length > 0`))
  await command('/o'); check('/o zeigt die Modi', await until(`document.querySelectorAll('[role=dialog] .sap-list-row').length === 2`)); await shot('Modusliste')
  await press('Escape', 27); await noDialog()

  for (const n of [3, 4, 5, 6]) { await command('/omm03'); check(`Modus ${n} öffnet`, await tabs(n)) }
  await command('/omm03')
  check('siebter Modus wird abgelehnt', await until(`document.querySelector('.sap-status-msg')?.innerText.includes('6 Modi')`)); await shot('Modi-Grenze')
  await js(`document.querySelector('.sap-status-msg').click()`)
  check('Statuszeile zeigt Einzelheiten', await until(`!!document.querySelector('.sap-msg-detail')`)); await shot('Meldungen')
  await press('Escape', 27); await noDialog()
  for (const n of [5, 4, 3, 2, 1]) { await command('/i'); if (!await tabs(n)) check(`/i löscht bis auf ${n}`, false) }
  check('/i löscht den Modus', await tabs(1))

  await js(`document.activeElement?.blur()`); await press('F1', 112)
  check('F1 zeigt Tasten und Befehle', await until(`${dialog}?.innerText.includes('/nend')`)); await shot('F1-Tasten')
  await press('Escape', 27); await noDialog()
  await js(`document.getElementById('command-field').focus()`); await press('F4', 115)
  check('F4 zeigt den Befehlsverlauf', await until(`document.querySelectorAll('.sap-command-entry').length > 1`)); await shot('Befehlsverlauf')
  await press('Escape', 27)

  await command('/n')
  const discard = `[...document.querySelectorAll('[role=alertdialog] button')].find((b) => b.innerText === 'Verwerfen')`
  check('/n fragt vor dem Verlust', await until(`!!${discard}`)); await js(`${discard}?.click()`)
  check('/n beendet', await until(`!document.querySelector('.sap-tab')`))

  const tiles = () => js(`document.querySelectorAll('.sap-fav-tile').length`)
  const before = await tiles()
  const star = `[...document.querySelectorAll('.sap-tree-star')].find((b) => b.getAttribute('aria-pressed') === 'false')`
  const label = await js(`${star}.getAttribute('aria-label')`)
  await js(`${star}.click()`); check(`Favorit hinzugefügt (${label})`, await until(`document.querySelectorAll('.sap-fav-tile').length === ${before + 1}`)); await shot('Favoriten')
  await js(`[...document.querySelectorAll('.sap-fav-tile')].length && [...document.querySelectorAll('.sap-tree-star[aria-pressed="true"]')].at(-1).click()`)
  check('Favorit entfernt', await until(`document.querySelectorAll('.sap-fav-tile').length === ${before}`))
}

export async function menuTests({ js, until, press, insert, check, shot, on = () => true }) {
  const q = JSON.stringify
  const run = Date.now().toString(36).toUpperCase()
  const idle = `!document.querySelector('.sap-commandrow [role=status]')`
  const messages = () => js(`[...document.querySelectorAll('.sap-screen-scroll .sap-msg-row')].map((e) => e.innerText.replace(/\\s+/g, ' ')).join(' | ')`)
  const field = (name) => js(`document.getElementById(${q('fld-' + name)})?.value`)
  const need = async (what, expression) => {
    if (!await until(`(${expression}) && ${idle}`)) throw new Error(`${what} (Meldungen: ${await messages()})`)
  }

  const setId = async (id, value) => {
    await need(`Eingabe ${id} fehlt`, `!!document.getElementById(${q(id)})`)
    await js(`(() => { const e = document.getElementById(${q(id)}); e.focus()
      Object.getOwnPropertyDescriptor(Object.getPrototypeOf(e), 'value').set.call(e, ${q(value)})
      e.dispatchEvent(new Event(e.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true })) })()`)
  }
  const set = (name, value) => setId(`fld-${name}`, value)
  const cell = (row, col, value, table = 'items') => setId(`cell-${table}-${row}-${col}`, value)
  const fnSel = (code) => `.sap-fkeybar button[title$="(${code})"]`
  const press1 = async (code) => {
    await need(`Funktion ${code} fehlt`, `!!document.querySelector(${q(fnSel(code))})`)
    await js(`document.querySelector(${q(fnSel(code))}).click()`)
  }
  const says = async (name, text) => {
    const ok = await until(`${idle} && [...document.querySelectorAll('.sap-msg-row')].some((e) => e.innerText.includes(${q(text)}))`)
    check(name, ok)
    if (!ok) throw new Error(`${name}: erwartet „${text}“, Meldungen: ${await messages()}`)
    return messages()
  }
  const screen = (id) => need(`Maske ${id} fehlt`, `document.querySelector('.sap-screen-title')?.innerText.includes(${q('· ' + id)})`)
  const openRow = async (text) => {
    const row = `[...document.querySelectorAll('.sap-table-pickable')].find((r) => r.innerText.includes(${q(text)}))`
    await need(`Zeile ${text} fehlt`, `!!${row}`)
    await js(`${row}.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))`)
  }
  const enter = async (id) => { await js(`document.getElementById(${q(id)}).focus()`); await press('Enter', 13) }
  // Über den Baum öffnen, nicht über das Befehlsfeld: geprüft wird der Menüeintrag.
  const menu = async (code) => {
    for (let i = 0; i < 5; i++) {
      await js(`[...document.querySelectorAll('.sap-tree-folder')].filter((b) => b.getAttribute('aria-expanded') === 'false').forEach((b) => b.click())`)
    }
    const leaf = `[...document.querySelectorAll('.sap-tree-leaf')].find((b) => b.querySelector('.sap-tree-code').innerText === ${q(code)})`
    await need(`Menüeintrag ${code} fehlt`, `!!${leaf}`)
    await js(`${leaf}.click()`)
    await need(`${code} startet nicht`, `document.querySelector('.sap-screen-title')?.innerText.includes(${q(code + ' ·')})`)
  }
  const close = async () => {
    await need('App kommt nicht zur Ruhe', 'true') // F12 wird während einer laufenden Aktion bewusst abgelehnt
    await press('F12', 123)
    if (!await until(`!document.querySelector('.sap-tab') && ${idle}`)) {
      throw new Error('F12 beendet nicht: ' + await js(`JSON.stringify({ tabs: [...document.querySelectorAll('.sap-tab')].map((e) => e.innerText),
        status: document.querySelector('.sap-commandrow [role=status]')?.innerText, titel: document.querySelector('.sap-screen-title')?.innerText,
        dialog: document.querySelector('[role=alertdialog],[role=dialog]')?.innerText, hinweise: [...document.querySelectorAll('.sap-toast')].map((e) => e.innerText) })`))
    }
  }

  const material = `E2E-${run}`

  // --- Material ---
  if (on('material') || on('orders')) {
    await menu('MM01')
    await set('number', material); await set('description', 'Schraube'); await set('price', '12,50')
    await press('F3', 114)
    check('F3 fragt bei ungesicherten Eingaben nach', await until(`!!document.querySelector('[role=alertdialog]')`))
    await js(`document.querySelector('[role=alertdialog] .sap-btn-primary').click()`)
    await shot('MM01'); await press1('SAVE')
    await says('MM01 legt Material an', `Material ${material} wurde angelegt`); await close()

    await menu('MM02'); await set('number', material); await enter('fld-number'); await screen('MM02.2')
    await set('description', 'Schraube M8'); await press1('SAVE')
    await says('MM02 ändert Material', `Material ${material} wurde geändert`); await shot('MM02'); await close()

    await menu('MM03'); await set('search', material.toLowerCase()); await press1('SEARCH'); await openRow(material); await screen('MM03.2')
    check('MM03 zeigt Material schreibgeschützt', await field('description') === 'Schraube M8' && await js(`document.getElementById('fld-description').readOnly`))
    await shot('MM03'); await press('F3', 114); await screen('MM03.1')
    check('F3 führt zur Trefferliste zurück', await js(`!!document.querySelector('.sap-table-pickable')`)); await close()
  }

  // --- Bestellung und Kundenauftrag ---
  if (on('orders')) {
    for (const [create, change, display, name, partner] of [
      ['ME21N', 'ME22N', 'ME23N', 'Bestellung', 'Lieferant'], ['VA01', 'VA02', 'VA03', 'Kundenauftrag', 'Kunde'],
    ]) {
      await menu(create); await press1('PARTNER_NEW')
      await set('name', `${partner} ${run}`); await press1('SAVE')
      await says(`${create} legt ${partner} an`, 'angelegt')
      // Material über die Wertehilfe in der zweiten Zeile, die erste bleibt leer
      await js(`document.getElementById('cell-items-1-1').focus()`); await press('F4', 115)
      const search = `document.querySelector('[role=dialog] input')`
      await need('Wertehilfe öffnet nicht', `!!${search}`)
      await js(`(() => { const e = ${search}; Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(e, ${q(material)})
        e.dispatchEvent(new Event('input', { bubbles: true })) })()`)
      await need('Wertehilfe findet Material nicht', `document.querySelectorAll('[role=option]').length === 1`)
      await shot(`${create}-Wertehilfe`)
      await js(`document.querySelector('[role=option]').click()`)
      await enter('cell-items-1-1')
      await need(`${create}: Material wird nicht ergänzt`, `document.getElementById('cell-items-0-2')?.value === 'Schraube M8'`)
      await press1('SAVE')
      await says(`${create} verlangt eine Menge`, 'Menge ist Pflicht')
      await cell(0, 3, '3'); await enter('cell-items-0-3')
      await need(`${create}: Gesamtwert falsch`, `document.getElementById('fld-total')?.value === '37,50'`)
      await shot(create); await press1('SAVE')
      const number = /(\d+) angelegt, Gesamtwert 37,50/.exec(await says(`${create} legt ${name} an`, 'Gesamtwert 37,50 EUR'))?.[1]
      await close()

      await menu(change); await set('number', number); await enter('fld-number'); await screen(change === 'ME22N' ? 'PO.DOC' : 'SO.DOC')
      await cell(0, 3, '4'); await press1('SAVE')
      await says(`${change} ändert ${name}`, `${number} gesichert`)
      check(`${change} rechnet neu`, await field('total') === '50,00'); await shot(change); await close()

      await menu(display); await openRow(`${partner} ${run}`)
      await need(`${display} zeigt den Beleg nicht`, `document.getElementById('fld-number')?.value === ${q(number)} && !!document.getElementById('fld-total')`)
      check(`${display} zeigt ${name} schreibgeschützt`, await field('total') === '50,00' && !await js(`!!document.querySelector('.sap-table [data-value-input]') || !!document.querySelector(${q(fnSel('SAVE'))})`))
      await shot(display); await close()

      await menu(change); await set('number', number); await enter('fld-number'); await press1('STORNO'); await press1('STORNO_OK')
      await says(`${change} storniert ${name}`, `${number} storniert`); await close()
    }
  }

  // --- Bestand, Lieferung, Rechnung, Belegfluss ---
  if (on('logistics')) {
    await menu('FB50')
    for (const code of ['ACCOUNTS_INIT', 'ACCOUNTS_ADD']) {
      if (await js(`!!document.querySelector(${q(fnSel(code))})`)) { await press1(code); await says(`FB50 ${code}`, code === 'ACCOUNTS_ADD' ? 'Standardkonten ergänzt' : 'Startkontenplan') }
    }
    await close()
    const goods = `LOG-${run}`
    await menu('MM01'); await set('number', goods); await set('description', 'Schraube M8'); await set('price', '10,00'); await press1('SAVE')
    await says('Material für Logistik', goods); await close()

    const order = async (code, partner, quantity) => {
      await menu(code); await press1('PARTNER_NEW'); await set('name', `${partner} ${run}`); await press1('SAVE'); await says(`${partner} für Logistik`, 'angelegt')
      await cell(0, 1, goods); await cell(0, 3, quantity); await press1('SAVE')
      const number = / (\d+) angelegt/.exec(await says(`${code} für Logistik`, 'Gesamtwert'))?.[1]
      await close()
      return number
    }
    const shots = new Set()
    let seen = 0
    // Vorgang zum Auftrag buchen; liefert die Belegnummer, die Maske <CODE>.DOC bleibt offen
    const post = async (code, number, fill = async () => {}) => {
      await menu(code); await set('order_number', number); await enter('fld-order_number'); await screen(`${code}.POST`)
      await fill(); await enter('fld-posting_date'); await says(`${code} prüft`, 'noch nicht gebucht')
      if (shots.add(code).size > seen) { seen = shots.size; await shot(code) }
      await press1('SAVE'); await screen(`${code}.DOC`)
      const text = await says(`${code} bucht`, 'gebucht')
      check(`${code} nennt den Buchungsbeleg`, text.includes('Buchungsbeleg'))
      return field('document_number')
    }

    const purchase = await order('ME21N', 'Lieferant', '10')
    const receipt = await post('MIGO', purchase, () => cell(0, 6, '4')); await close()
    await post('MIGO', purchase); await close()
    await post('MIRO', purchase, () => set('reference', `RE-${run}`)); await close()
    const sale = await order('VA01', 'Kunde', '3')
    await post('VL01N', sale); await close()
    const invoice = await post('VF01', sale)
    const customer = await field('partner')

    await press1('FLOW'); await screen('FLOW.1')
    const steps = `[...document.querySelectorAll('.sap-flow-row')]`
    check('FLOW zeichnet alle Belege', await js(`${steps}.length`) === 5)
    check('FLOW hebt die Faktura hervor', await js(`document.querySelector('.sap-flow-row[aria-current=true]')?.innerText.includes(${q(invoice)})`))
    check('FLOW setzt den Fokus auf den aktuellen Beleg', await js(`document.activeElement?.getAttribute('aria-current') === 'true'`))
    await new Promise((r) => setTimeout(r, 400)); await shot('FLOW')
    await js(`[...document.querySelectorAll('.sap-screen-scroll button')].find((b) => b.innerText.trim() === 'Als Tabelle').click()`)
    check('FLOW als Tabelle', await until(`document.querySelectorAll('.sap-table-pickable').length === 5`)); await shot('FLOW-Tabelle')
    await js(`[...document.querySelectorAll('.sap-screen-scroll button')].find((b) => b.innerText.trim() === 'Als Belegfluss').click()`)
    await until(`${steps}.length === 5`)
    await js(`${steps}[0].focus()`); await press('Enter', 13)
    await need('FLOW öffnet den Auftrag nicht', `document.getElementById('fld-number')?.value === ${q(sale)}`)
    await press('F3', 114); await screen('FLOW.1'); await close()

    // Zahlungsbedingungen am Partner, offene Posten vor der Zahlung
    await menu('BP'); await set('search', customer); await press1('EXECUTE'); await openRow(customer); await screen('BP.2')
    await set('net_days', '30'); await set('discount_days', '10'); await set('discount_rate', '2,00'); await shot('BP')
    await press1('SAVE'); await says('BP sichert die Bedingungen', 'gesichert'); await close()
    await menu('FBL5N'); await set('partner', customer); await press1('EXECUTE')
    await need('FBL5N zeigt die Faktura nicht', `document.querySelector('.sap-table tbody')?.innerText.includes(${q(invoice)})`)
    check('FBL5N summiert die offenen Posten', await field('sum_open') === '35,70'); await shot('FBL5N')
    await openRow(invoice); await screen('FLOW.1'); await close()
    await menu('FBL1N'); await press1('EXECUTE')
    await need('FBL1N zeigt die Eingangsrechnung nicht', `document.querySelector('.sap-table tbody')?.innerText.includes(${q('RE-' + run)})`); await shot('FBL1N'); await close()

    // Zahlung gleicht die Faktura aus; danach ist sie nicht mehr stornierbar
    await menu('F-28'); await set('partner', customer); await press1('EXECUTE'); await screen('F-28.2')
    await press1('ALL'); await says('F-28 schlägt den offenen Betrag vor', 'noch nicht gebucht')
    check('F-28 summiert den Zahlbetrag', await field('total') === '35,70'); await shot('F-28'); await press1('SAVE')
    await says('F-28 bucht die Zahlung', 'vollständig ausgeglichene Rechnungen: 1'); await close()
    await menu('F-28'); await set('partner', customer); await press1('EXECUTE'); await screen('F-28.2')
    await set('advance', '10,00'); await press1('SAVE'); await says('F-28 bucht eine Anzahlung', 'Zahlung über 10,00'); await close()
    await menu('FBL5N'); await set('partner', customer); await press1('EXECUTE')
    check('FBL5N zeigt die Anzahlung', await until(`document.getElementById('fld-sum_open')?.value === '-10,00'`)); await close()
    await menu('VF01'); await set('document_number', invoice); await enter('fld-document_number'); await screen('VF01.DOC')
    check('VF01 zeigt die Faktura als bezahlt', await field('paid') === '35,70' && await field('open') === '0,00'); await shot('VF01-bezahlt')
    await press1('STORNO'); await press1('STORNO_OK'); await says('VF01 sperrt Storno nach Zahlung', 'gleicht sie aus'); await close()

    // Mahnlauf: Faktura mit altem Datum mahnen, Brief anzeigen
    const old = new Date(Date.now() - 20 * 864e5)
    const past = [old.getDate(), old.getMonth() + 1, old.getFullYear()].map((n) => String(n).padStart(2, '0')).join('.')
    const late = await order('VA01', 'Kunde Mahnung', '1')
    await post('VL01N', late, () => set('posting_date', past)); await close()
    const lateInvoice = await post('VF01', late, async () => { await set('document_date', past); await set('posting_date', past) })
    const debtor = await field('partner'); await close()
    await menu('F150'); await set('partner', debtor); await press1('EXECUTE'); await screen('F150.2'); await shot('F150')
    await press1('SAVE'); await says('F150 erstellt die Mahnung', '1 Mahnungen erstellt'); await openRow(debtor); await screen('F150.4')
    check('F150 zeigt den Brief', await js(`document.querySelector('.sap-table tbody').innerText.includes(${q('Rechnung ' + lateInvoice)})`)); await shot('F150-Brief'); await close()

    // Kontoauszug: einfügen, Umsatz der Mahnung zuordnen, buchen
    const booked = new Date().toLocaleDateString('sv')
    const statement = `<?xml version="1.0"?><Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.08"><BkToCstmrStmt><Stmt><Acct><Id><IBAN>DE02120300000000202051</IBAN></Id></Acct>
<Ntry><Amt Ccy="EUR">11.90</Amt><CdtDbtInd>CRDT</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts><BookgDt><Dt>${booked}</Dt></BookgDt><NtryDtls><TxDtls><RltdPties><Dbtr><Pty><Nm>Kunde Mahnung</Nm></Pty></Dbtr></RltdPties><RmtInf><Ustrd>Rechnung ${lateInvoice}</Ustrd></RmtInf></TxDtls></NtryDtls></Ntry></Stmt></BkToCstmrStmt></Document>`
    await menu('FF_5'); await set('xml', statement); await press1('IMPORT'); await says('FF_5 liest den Kontoauszug', '1 Umsätze übernommen'); await shot('FF_5')
    await openRow(lateInvoice); await screen('FF_5.2'); check('FF_5 schlägt den Kunden vor', await field('partner') === debtor); await shot('FF_5-Umsatz')
    await press1('ASSIGN'); await says('FF_5 schlägt den Ausgleich vor', 'passt genau'); await press1('SAVE'); await says('FF_5 bucht nach Bestätigung', 'vollständig ausgeglichene Rechnungen: 1'); await close()

    // Teillieferungen und Storno: Verzweigung im Belegfluss der Bestellung
    await menu('MIGO'); await set('document_number', receipt); await enter('fld-document_number'); await screen('MIGO.DOC')
    await press1('STORNO'); await says('MIGO sperrt Storno nach Rechnung', 'ist nachgefolgt'); await close()
    const second = await order('ME21N', 'Lieferant B', '10')
    const wrong = await post('MIGO', second, () => cell(0, 6, '4'))
    await press1('STORNO'); await press1('STORNO_OK'); await says('MIGO storniert', 'storniert'); await close()
    await post('MIGO', second, () => cell(0, 6, '6')); await close()
    await menu('ME23N'); await set('number', second); await enter('fld-number'); await press1('FLOW'); await screen('FLOW.1')
    check('FLOW benennt den Storno', await js(`document.querySelector('.sap-flow-list').innerText.includes(${q('Storniert Wareneingang ' + wrong)}) || document.querySelector('.sap-flow-list').innerText.includes(${q(wrong)})`))
    await new Promise((r) => setTimeout(r, 400)); await shot('FLOW-Storno'); await close()

    await menu('MMBE'); await set('search', goods); await press1('EXECUTE')
    await need('MMBE zeigt das Material nicht', `document.querySelectorAll('.sap-table-pickable, .sap-table tbody tr').length > 0 && document.querySelector('.sap-table tbody')?.innerText.includes(${q(goods)})`)
    check('MMBE rechnet den Bestand', await js(`/12,?0*/.test(document.querySelector('.sap-table tbody').innerText)`)); await shot('MMBE'); await close()
    await menu('MB51'); await set('material', goods); await press1('EXECUTE')
    check('MB51 zeigt alle Bewegungen', await until(`${idle} && document.querySelectorAll('.sap-table-pickable').length === 7`)); await shot('MB51')
    await js(`document.querySelector('.sap-table-pickable').dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))`)
    await need('MB51 öffnet den Beleg nicht', `!!document.getElementById('fld-document_number')`); await close()
  }

  // --- Buchhaltung ---
  if (on('finance')) {
    await menu('FB50')
    if (await js(`!!document.querySelector(${q(fnSel('ACCOUNTS_INIT'))})`)) { await press1('ACCOUNTS_INIT'); await says('FB50 legt Startkontenplan an', 'Startkontenplan') }
    await set('header_text', `Barabhebung ${run}`)
    await cell(0, 1, '1010'); await cell(0, 3, '119,75'); await cell(1, 1, '1020'); await cell(1, 4, '100')
    await press1('SAVE'); await says('FB50 verlangt Soll gleich Haben', 'nicht ausgeglichen')
    await cell(1, 4, '119,75'); await enter('cell-items-1-4'); await says('FB50 prüft den Beleg', 'ausgeglichen, aber noch nicht gebucht')
    await shot('FB50'); await press1('SAVE')
    const doc = /Beleg (\d+)\/\d+ wurde gebucht/.exec(await says('FB50 bucht den Beleg', 'wurde gebucht'))?.[1]
    await close()

    await menu('FBL3N'); await press1('EXECUTE'); await shot('FBL3N'); await openRow('1010'); await screen('FBL3N.2'); await shot('FBL3N-Einzelposten')
    await openRow(`Barabhebung ${run}`); await screen('FBL3N.3')
    check('FBL3N zeigt den Beleg', await field('number') === doc)
    await press1('REVERSE'); await screen('FBL3N.4'); await press1('SAVE')
    await says('FBL3N storniert den Beleg', 'storniert'); await close()

    await menu('OB52'); await set('year', '2001'); await enter('fld-year'); await need('OB52 lädt das Jahr nicht', `document.querySelector('.sap-table tbody')?.innerText.includes('01/2001')`)
    const state = await js(`document.getElementById('cell-periods-0-1').value`)
    await cell(0, 1, state === 'OPEN' ? 'LOCKED' : 'OPEN', 'periods'); await shot('OB52'); await press1('SAVE')
    await says('OB52 ändert die Periode', '1 Buchungsperioden geändert'); await close()

    // Jahresabschluss für ein Jahr vor allen anderen Belegen; am Ende ist es wieder offen und erneut verwendbar
    const lockYear = async (to) => {
      await menu('OB52'); await set('year', '1999'); await enter('fld-year')
      await need('OB52 lädt 1999 nicht', `document.querySelector('.sap-table tbody')?.innerText.includes('01/1999')`)
      for (let i = 0; i < 12; i++) await cell(i, 1, to, 'periods')
      await press1('SAVE')
    }
    const bookYear = async () => {
      await menu('FB50'); await set('posting_date', '30.06.1999'); await set('document_date', '30.06.1999')
      await cell(0, 1, '1020'); await cell(0, 3, '10'); await cell(1, 1, '4010'); await cell(1, 4, '10'); await press1('SAVE')
    }
    await bookYear(); await says('FB50 bucht in 1999', 'wurde gebucht'); await close()
    await menu('FC10'); await press1('EXECUTE'); await need('FC10 zeigt keine Bilanz', `document.querySelectorAll('.sap-table').length === 3`); await shot('FC10'); await close()
    await lockYear('LOCKED'); await says('OB52 sperrt das Jahr', '12 Buchungsperioden geändert'); await close()
    await menu('FAGLGVTR'); await set('year', '1999'); await press1('EXECUTE'); await screen('FAGLGVTR.2')
    await says('FAGLGVTR Testlauf ohne Hindernisse', 'Testlauf ohne Hindernisse'); await shot('FAGLGVTR'); await press1('SAVE')
    await says('FAGLGVTR schließt das Jahr ab', 'Geschäftsjahr 1999 ist abgeschlossen'); await close()
    await lockYear('OPEN'); await says('OB52 hält das abgeschlossene Jahr', 'Bitte zuerst den Abschluss'); await press('F12', 123)
    const lose = `[...document.querySelectorAll('[role=alertdialog] button')].find((b) => b.innerText === 'Verwerfen')`
    if (await until(`!!${lose}`, 1500)) await js(`${lose}.click()`)
    await need('OB52 schließt nicht', `!document.querySelector('.sap-tab')`)
    await menu('FAGLGVTR'); await set('year', '1999'); await press1('EXECUTE'); await screen('FAGLGVTR.2'); await press1('REOPEN'); await screen('FAGLGVTR.3')
    await press1('SAVE'); await says('FAGLGVTR nimmt den Abschluss zurück', 'wurde zurückgenommen'); await close()
    await lockYear('OPEN'); await says('OB52 öffnet das Jahr wieder', '12 Buchungsperioden geändert'); await close()
  }

  // --- Benutzer ---
  if (on('users')) {
    const name = `e2e-${run.toLowerCase()}`
    const secret = `Pw-${run}-${Math.random().toString(36).slice(2, 10)}`
    await menu('SU01'); await press1('CREATE')
    await set('username', name); await set('password', secret); await set('password_repeat', secret)
    await cell(0, 0, 'X', 'roles'); await shot('SU01-Anlegen'); await press1('SAVE')
    await says('SU01 legt Benutzer an', `Benutzer ${name} wurde angelegt`); await shot('SU01')
    await press1('LOCK'); await says('SU01 sperrt', 'wurde gesperrt')
    await press1('UNLOCK'); await says('SU01 entsperrt', 'wurde entsperrt')
    await press1('ROLES'); await cell(0, 0, '', 'roles'); await press1('SAVE'); await says('SU01 ändert Rollen', 'wurden geändert')
    await press1('RESET'); await set('password', secret + 'x'); await set('password_repeat', secret + 'x'); await press1('SAVE')
    await says('SU01 setzt Passwort zurück', 'zurückgesetzt'); await close()
  }

  // --- Sprache: jede Maske offen umschalten, kein deutscher Text darf bleiben ---
  if (on('language')) {
    const german = `/[äöüÄÖÜß]|\\b(und|oder|nicht|ist|sind|wird|wurde|kein|keine|bitte|mit|für|von|bis|aus|zu|der|die|das|Beleg|Belege|Konto|Menge|Preis|Datum|Betrag|Kunde|Lieferant|Bestellung|Auftrag|Kundenauftrag|Bezeichnung|Notiz|Suche|Suchen|Anlegen|Anzeigen|Sichern|Abbrechen|Hilfe|Benutzer|Rolle|Rollen|Gesperrt|Aktiv|Summe|Saldo|Bestand|Einheit|Nummer|Referenz|Sprache|Bereit|Mandant|Weiter|Zeile|Zeilen|Position|Positionen|Ja|Nein|Offen|Auswahl)\\b/`
    // Sichtbare Texte, Tooltips, Platzhalter und Auswahltexte; ohne Eingaben und Stammdaten in Zellen.
    const leftovers = () => js(`(() => {
      const out = new Set(), add = (v) => { v = (v ?? '').trim(); if (v && ${german}.test(v)) out.add(v.slice(0, 70)) }
      const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
      while (walk.nextNode()) { const e = walk.currentNode.parentElement
        if (!e.closest('script,style,td,option') && e.checkVisibility()) add(walk.currentNode.data) }
      for (const e of document.querySelectorAll('[title],[aria-label],[placeholder],option')) if (e.checkVisibility() || e.tagName === 'OPTION')
        for (const v of [e.title, e.getAttribute('aria-label'), e.placeholder, e.tagName === 'OPTION' ? e.textContent : '']) add(v)
      return [...out].filter((v) => !/^(Sprache: )?Deutsch$|: Deutsch$/.test(v)).join(' | ') })()`)
    const language = async (to) => {
      const button = `[...document.querySelectorAll('.sap-menubar button')].find((b) => b.innerText.trim() === 'System')`
      await js(`${button}.click()`)
      const item = `[...document.querySelectorAll('.sap-menu-dropdown button')].find((b) => b.innerText.includes(${q(to === 'en' ? 'English' : 'Deutsch')}))`
      await need('Sprachwechsel fehlt im Menü', `!!${item}`)
      const tree = await js(`document.querySelector('.sap-tree-leaf .sap-tree-desc').innerText`)
      await js(`${item}.click()`)
      await need('Sprache wechselt nicht', `document.documentElement.lang === ${q(to)}`)
      check(`Baum wechselt auf ${to}`, await until(`document.querySelector('.sap-tree-leaf .sap-tree-desc')?.innerText !== ${q(tree)}`))
    }
    const title = () => js(`document.querySelector('.sap-screen-title')?.innerText`)
    await js(`[...document.querySelectorAll('.sap-tree-folder')].filter((b) => b.getAttribute('aria-expanded') === 'false').forEach((b) => b.click())`)
    const codes = [...new Set(await js(`[...document.querySelectorAll('.sap-tree-leaf .sap-tree-code')].map((e) => e.innerText)`))]
    await language('en')
    const start = await leftovers(); check(`Startseite ohne deutsche Texte${start && ': ' + start}`, !start); await shot('Start-EN')
    // Alle Menüs samt Dialogen, ihren Reitern und der Verwaltung
    const clean = async (where) => { const rest = await leftovers(); check(`${where} ohne deutsche Texte${rest && ': ' + rest}`, !rest) }
    const wait = (ms) => new Promise((r) => setTimeout(r, ms))
    const modal = `[...document.querySelectorAll('[aria-modal="true"]')].at(-1)`
    const tabs = async (where, scope) => {
      const all = `[...(${scope})?.querySelectorAll('.sap-admin-nav button') ?? []]`
      for (let i = 0; i < await js(`${all}.length`); i++) {
        const name = await js(`${all}[${i}].innerText`)
        await js(`${all}[${i}].click()`); await wait(400)
        await clean(`${where} ${name}`)
      }
    }
    const menuButtons = `[...document.querySelectorAll('.sap-menubar .sap-menu-item')]`
    for (let m = 0; m < await js(`${menuButtons}.length`); m++) {
      await js(`${menuButtons}[${m}].click()`); await wait(100)
      const top = await js(`${menuButtons}[${m}].innerText`)
      await clean(`Menü ${top}`)
      const items = await js(`[...document.querySelectorAll('.sap-menu-dropdown button')].map((b) => b.disabled ? '' : b.querySelector('span').innerText)`)
      await js(`${menuButtons}[${m}].click()`)
      for (const [i, item] of items.entries()) {
        // Abmelden, Darstellung, Sprache und Favoriten prüfen eigene Tests
        if (!item || /^(Log|Theme|Appearance|Language|Easy|Show|Hide|Toggle|Create|Change p?u|Maintain)/.test(item) && !/password/i.test(item)) continue
        await js(`${menuButtons}[${m}].click()`); await wait(100)
        await js(`document.querySelectorAll('.sap-menu-dropdown button')[${i}].click()`); await wait(400)
        await clean(`${top} → ${item}`)
        if (await js(`!!${modal}`)) {
          await shot(`Dialog-${item.replace(/\W+/g, '-')}-EN`)
          await press('Escape', 27); await need(`Dialog ${item} schließt nicht`, `!${modal}`)
        } else if (/^Administration/.test(item)) {
          await tabs('Verwaltung', `document`); await shot('Verwaltung-EN')
          await js(`${menuButtons}[${m}].click()`); await wait(100)
          await js(`document.querySelectorAll('.sap-menu-dropdown button')[${i}].click()`)
        } else if (await js(`!!document.querySelector('.sap-tab')`)) await close() // Der Punkt hat eine Transaktion geöffnet
      }
    }
    await language('de')
    for (const c of codes) {
      await menu(c)
      const before = await title()
      await language('en')
      const changed = await until(`document.querySelector('.sap-screen-title')?.innerText !== ${q(before)}`)
      const rest = await leftovers()
      check(`${c} wechselt offen auf Englisch${rest && ': ' + rest}`, changed && !rest)
      if (['ME21N', 'FBL3N', 'MIGO', 'SU01'].includes(c)) await shot(`${c}-EN`)
      await language('de')
      check(`${c} wechselt zurück`, await until(`document.querySelector('.sap-screen-title')?.innerText === ${q(before)}`))
      await close()
    }

    await menu('ME21N'); await language('en')
    await js(`document.querySelector('input[data-date] + button').click()`)
    check('Kalender ist englisch', await until(`/^(January|February|March|April|May|June|July|August|September|October|November|December) \\d{4}$/.test(document.querySelector('.sap-calendar strong')?.innerText)`))
    await shot('Kalender-EN'); await press('Escape', 27)
    check('Escape schließt den Kalender', await until(`!document.querySelector('.sap-calendar')`))
    await language('de'); await close()

    // Echte Tastatureingabe in Zahlenfelder; der Wert überlebt den Sprachwechsel.
    await menu('MM01'); await set('description', 'Größe & Maß')
    await js(`document.getElementById('fld-price').focus()`)
    await new Promise((r) => setTimeout(r, 100)) // „0,00“ wird beim Fokus markiert
    for (const text of ['a', '1', 'x', '2', ',', '-', '5']) await insert(text)
    { const v = await field('price'); check(`Preis nimmt beim Tippen nur Zahlen an (${v})`, v === '12,5') }
    await insert('EUR 7'); check('Einfügen wird bereinigt', await field('price') === '12,57')
    await language('en')
    await until(`document.querySelector('.sap-screen-title')?.innerText.includes('Create')`)
    check('Eingaben überleben den Sprachwechsel', await field('price') === '12,57' && await field('description') === 'Größe & Maß')
    await language('de'); await press('F12', 123)
    const discard = `[...document.querySelectorAll('[role=alertdialog] button')].find((b) => b.innerText === 'Verwerfen')`
    const asked = await until(`!!${discard}`); check('F12 fragt bei ungesicherten Eingaben nach', asked)
    if (asked) await js(`${discard}.click()`)
    await need('Verwerfen beendet nicht', `!document.querySelector('.sap-tab')`)
  }
}
