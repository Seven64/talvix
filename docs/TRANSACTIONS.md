# Transaktionen

**Stand:** 2026-12-26, Version 0.7.0. Alle Transaktionen mit ihren Anleitungen. Grundlagen der Bedienung:
[Benutzerhandbuch](BENUTZERHANDBUCH.md).

## Übersicht

Jede Transaktion startet mit ihrem Code oder dem eigenen Code. „Rollen“ nennt die [Vorlagenrollen](transactions/benutzer.md#vorlagenrollen),
die das Recht enthalten; „–“ heißt: keine Vorlagenrolle, nur `FULL_ACCESS` oder eine eigene Rolle.

### Einkauf

| Code | Eigener Code | Aufgabe | Rollen | Anleitung |
|---|---|---|---|---|
| `ME21N` | `MM.PUR.010` | Bestellung anlegen | `PURCHASING` | [bestellung.md](transactions/bestellung.md) |
| `ME22N` | `MM.PUR.020` | Bestellung ändern, stornieren, Restmengen schließen | `PURCHASING` | [bestellung.md](transactions/bestellung.md) |
| `ME23N` | `MM.PUR.030` | Bestellung anzeigen | `PURCHASING`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [bestellung.md](transactions/bestellung.md) |
| `ME11` | `MM.PRS.010` | Einkaufspreise pflegen | `PURCHASING` | [Preise](LOGISTIK-ERWEITERT.md#preisfindung-und-rabatte) |
| `ME13` | `MM.PRS.030` | Einkaufspreise anzeigen | `PURCHASING`, `DISPLAY` | [Preise](LOGISTIK-ERWEITERT.md#preisfindung-und-rabatte) |

### Verkauf

| Code | Eigener Code | Aufgabe | Rollen | Anleitung |
|---|---|---|---|---|
| `VA01` | `SD.AUF.010` | Kundenauftrag, Retoure oder Gutschriftsanforderung anlegen | `SALES` | [kundenauftrag.md](transactions/kundenauftrag.md) |
| `VA02` | `SD.AUF.020` | Kundenauftrag ändern, stornieren, Restmengen schließen | `SALES` | [kundenauftrag.md](transactions/kundenauftrag.md) |
| `VA03` | `SD.AUF.030` | Kundenauftrag anzeigen | `SALES`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [kundenauftrag.md](transactions/kundenauftrag.md) |
| `VL01N` | `SD.LIE.010` | Warenausgang zum Kundenauftrag | `WAREHOUSE`, `WAREHOUSE_LEAD` | [logistik.md](transactions/logistik.md) |
| `VF01` | `SD.FAK.010` | Faktura und Rechnungskorrektur, PDF, XRechnung, ZUGFeRD | `SALES` | [logistik.md](transactions/logistik.md) |
| `ZRET` | `SD.RET.010` | Retoureneingang | `WAREHOUSE`, `WAREHOUSE_LEAD` | [Retouren](LOGISTIK-ERWEITERT.md#retouren-und-gutschriften) |
| `VK11` | `SD.PRS.010` | Verkaufspreise pflegen | `SALES` | [Preise](LOGISTIK-ERWEITERT.md#preisfindung-und-rabatte) |
| `VK13` | `SD.PRS.030` | Verkaufspreise anzeigen | `SALES`, `DISPLAY` | [Preise](LOGISTIK-ERWEITERT.md#preisfindung-und-rabatte) |
| `ZKASSE` | `SD.KAS.010` | Umsätze des Kassensystems einlesen, prüfen, buchen | `ACCOUNTING`, `ACCOUNTING_LEAD` | [KASSE.md](KASSE.md) |

### Material und Bestand

| Code | Eigener Code | Aufgabe | Rollen | Anleitung |
|---|---|---|---|---|
| `MM01` | `MM.MAT.010` | Material anlegen | `PURCHASING` | [material.md](transactions/material.md) |
| `MM02` | `MM.MAT.020` | Material ändern, sperren | `PURCHASING` | [material.md](transactions/material.md) |
| `MM03` | `MM.MAT.030` | Material anzeigen | `PURCHASING`, `SALES`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `DISPLAY`, `PRODUCTION` | [material.md](transactions/material.md) |
| `ZLABEL` | `MM.MAT.040` | Etiketten mit Barcode drucken, DYMO-Formate | `PURCHASING`, `WAREHOUSE`, `WAREHOUSE_LEAD` | [material.md](transactions/material.md#etiketten-drucken-zlabel) |
| `MIGO` | `MM.BEW.010` | Wareneingang zur Bestellung | `WAREHOUSE`, `WAREHOUSE_LEAD` | [logistik.md](transactions/logistik.md) |
| `ZSCAN` | `MM.BEW.030` | Ware scannen: Ein- und Ausgang mit Barcode, Produkt nachschlagen und anlegen | `WAREHOUSE`, `WAREHOUSE_LEAD` | [logistik.md](transactions/logistik.md#ware-scannen-zscan) |
| `MB1C` | `MM.BEW.040` | Wareneingang ohne Bestellung | `WAREHOUSE_LEAD` | [logistik.md](transactions/logistik.md#ohne-bestellung-oder-auftrag-mb1c-mb1a) |
| `MB1A` | `MM.BEW.050` | Warenausgang ohne Auftrag | `WAREHOUSE_LEAD` | [logistik.md](transactions/logistik.md#ohne-bestellung-oder-auftrag-mb1c-mb1a) |
| `MMBE` | `MM.BST.010` | Bestandsübersicht | `PURCHASING`, `SALES`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `DISPLAY`, `PRODUCTION` | [logistik.md](transactions/logistik.md) |
| `MB51` | `MM.BEW.020` | Materialbewegungen | `PURCHASING`, `WAREHOUSE`, `WAREHOUSE_LEAD`, `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY`, `PRODUCTION` | [logistik.md](transactions/logistik.md) |

### Fertigung

| Code | Eigener Code | Aufgabe | Rollen | Anleitung |
|---|---|---|---|---|
| `CS01` | `PP.STL.010` | Stückliste anlegen | `PRODUCTION` | [Fertigung](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung) |
| `CS02` | `PP.STL.020` | Stückliste ändern | `PRODUCTION` | [Fertigung](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung) |
| `CS03` | `PP.STL.030` | Stückliste anzeigen | `DISPLAY`, `PRODUCTION` | [Fertigung](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung) |
| `CO01` | `PP.AUF.010` | Fertigungsauftrag anlegen | `PRODUCTION` | [Fertigung](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung) |
| `CO02` | `PP.AUF.020` | Fertigungsauftrag ändern, abschließen, stornieren | `PRODUCTION` | [Fertigung](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung) |
| `CO03` | `PP.AUF.030` | Fertigungsauftrag anzeigen | `DISPLAY`, `PRODUCTION` | [Fertigung](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung) |
| `CO11N` | `PP.RUE.010` | Fertigung rückmelden, Rückmeldung stornieren | `PRODUCTION` | [Fertigung](LOGISTIK-ERWEITERT.md#stücklisten-und-fertigung) |

### Buchhaltung

| Code | Eigener Code | Aufgabe | Rollen | Anleitung |
|---|---|---|---|---|
| `FB50` | `FI.BEL.010` | Sachkontenbeleg buchen, Konten anlegen | `ACCOUNTING`, `ACCOUNTING_LEAD` | [buchhaltung.md](transactions/buchhaltung.md) |
| `FBL3N` | `FI.KTO.010` | Kontensalden, Einzelposten, Storno | `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [buchhaltung.md](transactions/buchhaltung.md) |
| `MIRO` | `FI.REC.010` | Eingangsrechnung zur Bestellung, E-Rechnung einlesen | `ACCOUNTING`, `ACCOUNTING_LEAD` | [logistik.md](transactions/logistik.md) |
| `FBL5N` | `FI.OPS.010` | Offene Posten Kunden | `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [buchhaltung.md](transactions/buchhaltung.md) |
| `FBL1N` | `FI.OPS.020` | Offene Posten Lieferanten | `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [buchhaltung.md](transactions/buchhaltung.md) |
| `F-28` | `FI.ZAH.010` | Zahlungseingang mit Skonto und Anzahlung | `ACCOUNTING`, `ACCOUNTING_LEAD` | [buchhaltung.md](transactions/buchhaltung.md) |
| `F-53` | `FI.ZAH.020` | Zahlungsausgang mit Skonto und Anzahlung | `ACCOUNTING`, `ACCOUNTING_LEAD` | [buchhaltung.md](transactions/buchhaltung.md) |
| `F150` | `FI.MAH.010` | Mahnlauf | `ACCOUNTING`, `ACCOUNTING_LEAD` | [buchhaltung.md](transactions/buchhaltung.md) |
| `FF_5` | `FI.BNK.010` | Kontoauszug einlesen und zuordnen | `ACCOUNTING`, `ACCOUNTING_LEAD` | [buchhaltung.md](transactions/buchhaltung.md) |
| `OB52` | `FI.PER.010` | Buchungsperioden sperren und öffnen | `ACCOUNTING_LEAD` | [buchhaltung.md](transactions/buchhaltung.md) |
| `FC10` | `FI.BIL.010` | Bilanz und Gewinn- und Verlustrechnung | `ACCOUNTING`, `ACCOUNTING_LEAD`, `DISPLAY` | [buchhaltung.md](transactions/buchhaltung.md) |
| `FAGLGVTR` | `FI.ABS.010` | Jahresabschluss | `ACCOUNTING_LEAD` | [buchhaltung.md](transactions/buchhaltung.md) |

### Steuer und Übergabe

| Code | Eigener Code | Aufgabe | Rollen | Anleitung |
|---|---|---|---|---|
| `FTXP` | `FI.STK.010` | Steuerkennzeichen für DATEV, E-Rechnung und Voranmeldung zuordnen | `ACCOUNTING_LEAD` | [Einrichten](DACH-FINANZEN.md#einrichten) |
| `ZDATEV` | `FI.DAT.010` | DATEV-Export | `ACCOUNTING_LEAD` | [DATEV-Export](DACH-FINANZEN.md#datev-export-zdatev) |
| `ZGOBD` | `FI.PRF.010` | Prüferexport (Z3) | `ACCOUNTING_LEAD` | [Prüferexport](DACH-FINANZEN.md#prüferexport-zgobd) |
| `FOTV` | `FI.UST.010` | Umsatzsteuer-Voranmeldung | `ACCOUNTING_LEAD` | [Voranmeldung](DACH-FINANZEN.md#umsatzsteuer-voranmeldung-fotv) |

### Verwaltung

| Code | Eigener Code | Aufgabe | Rollen | Anleitung |
|---|---|---|---|---|
| `BP` | `MD.PAR.010` | Geschäftspartner und Zahlungsbedingungen pflegen | `ACCOUNTING`, `ACCOUNTING_LEAD` | [buchhaltung.md](transactions/buchhaltung.md) |
| `OBY6` | `MD.FIR.010` | Firmenprofil pflegen | `ACCOUNTING_LEAD` | [Einrichten](DACH-FINANZEN.md#einrichten) |
| `ZIMPORT` | `SY.IMP.010` | Datenübernahme aus CSV und XLSX | `ACCOUNTING_LEAD` | [IMPORT.md](IMPORT.md) |
| `SU01` | `SY.BEN.010` | Benutzer pflegen | – | [benutzer.md](transactions/benutzer.md) |

Jeder Code braucht das Recht `transaction/<Code> execute`. Rechte vergibt die Administration unter „Verwaltung → Rollen“.
Bestehende Mandanten erhalten neue Rechte nicht von selbst: [Rechte nach dem Update](INSTALLATION.md#rechte-nach-dem-update).
Was TALVIX fachlich nicht abdeckt, steht im [Benutzerhandbuch](BENUTZERHANDBUCH.md#10-grenzen).

## Tasten in allen Masken

| Taste | Wirkung |
|---|---|
| Eingabetaste in einem Feld | prüfen und ergänzen, speichert nichts |
| `Strg+S` | sichern oder buchen |
| Doppelklick auf eine Zeile | Zeile öffnen |
| `F4` | Wertehilfe |
| `F3` | eine Maske zurück; auf der ersten Maske Transaktion beenden |
| `F12` | Transaktion beenden, nichts speichern |

Bevor ungesicherte Eingaben verloren gehen, fragt die App nach. Zahlenfelder nehmen `1234,5`, `1234.5` oder `1.234,50` an.
