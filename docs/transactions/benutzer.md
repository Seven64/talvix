# Benutzer pflegen (SU01)

**Stand:** 2026-12-26, Version 0.7.0. Allgemeine Bedienung der Masken: [TRANSACTIONS.md](../TRANSACTIONS.md).

## Zweck

`SU01` sucht Benutzer des eigenen Mandanten, legt sie an, ordnet Rollen zu oder entzieht sie, sperrt und entsperrt
Benutzer und setzt Passwörter zurück.

## Bedienung

### Suchen

1. `SU01` starten. Die Liste zeigt die Benutzer alphabetisch.
2. Teil des Benutzernamens eintragen, dann „Suchen“ oder `ENTER`. Groß- und Kleinschreibung ist egal.
3. Zeile doppelt anklicken, um den Benutzer zu öffnen.

Die Liste zeigt höchstens 200 Benutzer. Gibt es mehr, erscheint ein Hinweis; dann die Suche eingrenzen.

### Anlegen

1. In der Liste „Anlegen“ wählen.
2. Benutzername, Passwort und Wiederholung eintragen.
3. Bei den gewünschten Rollen in der Spalte „Zugeordnet“ „Ja“ wählen. Ohne das Recht zur Rollenvergabe fehlt die
   Tabelle, und der Benutzer entsteht ohne Rollen.
4. „Sichern“ (Strg+S). Danach ist der neue Benutzer geöffnet.

`ENTER` speichert nicht. Nach `ENTER` und nach jeder Fehlermeldung sind die Passwortfelder leer und neu auszufüllen.

### Rollen ändern

1. Benutzer öffnen, „Rollen ändern“ wählen. Zugeordnete Rollen stehen oben.
2. „Zugeordnet“ auf „Ja“ stellen oder leeren. Zeilen lassen sich nicht hinzufügen oder entfernen.
3. „Sichern“. „Zurück“ verwirft die Auswahl.

Abgelaufene Zuordnungen gelten als nicht vorhanden und lassen sich neu vergeben; sie gelten dann ab sofort und
unbefristet. Künftige Zuordnungen gelten als vorhanden. Bleibt eine Rolle auf „Ja“, bleibt auch ihre Befristung.

### Vorlagenrollen

Jeder neue Mandant erhält diese Rollen. In einem bestehenden Mandanten legt der Befehl `bootstrap` nur fehlende Rollen an, und nur in dem
Mandanten aus `TALVIX_BOOTSTRAP_TENANT`. Eine vorhandene Rolle bleibt unverändert, auch wenn Transaktionen hinzukommen. Was nach einem Update
zu tun ist: [Rechte nach dem Update](../INSTALLATION.md#rechte-nach-dem-update).

| Rolle | Aufgabe | Transaktionen |
|---|---|---|
| `PURCHASING` | Einkauf | `ME21N`–`ME23N`, `MM01`–`MM03`, `ZLABEL`, `MMBE`, `MB51`, `ME11`, `ME13` |
| `SALES` | Verkauf | `VA01`–`VA03`, `VF01`, `MM03`, `MMBE`, `VK11`, `VK13` |
| `WAREHOUSE` | Lager | `MIGO`, `VL01N`, `MMBE`, `MB51`, `MM03`, `ME23N`, `VA03`, `ZRET`, `ZSCAN`, `ZLABEL` |
| `WAREHOUSE_LEAD` | Lagerleitung | wie `WAREHOUSE`, dazu `MB1C` und `MB1A`: Buchungen ohne Bestellung oder Auftrag |
| `ACCOUNTING` | Buchhaltung | `FB50`, `FBL3N`, `FC10`, `MIRO`, `BP`, `F150`, `FF_5`, Zahlungen und offene Posten, `ZKASSE`, dazu `ME23N`, `VA03`, `MB51` |
| `ACCOUNTING_LEAD` | Buchhaltungsleitung | wie `ACCOUNTING`, dazu `OB52`, `FAGLGVTR`, `OBY6`, `FTXP`, `ZDATEV`, `ZGOBD`, `FOTV` und `ZIMPORT` |
| `DISPLAY` | nur Anzeige | `ME23N`, `VA03`, `MM03`, `MMBE`, `MB51`, `FBL3N`, `FC10`, offene Posten, `ME13`, `VK13`, `CS03`, `CO03` |
| `PRODUCTION` | Fertigung | `CS01`–`CS03`, `CO01`–`CO03`, `CO11N`, `MM03`, `MMBE`, `MB51` |

Keine Vorlagenrolle darf Benutzer, Rollen oder Mandanten verwalten. Bestellen und Bezahlen liegen in getrennten Rollen; TALVIX prüft
aber nicht, ob jemand beide zugleich hat. Rechnung und Zahlung liegen gemeinsam in `ACCOUNTING`: Wer hier ein Vier-Augen-Prinzip
braucht, legt dafür eigene Rollen an.

### Sperren und Entsperren

Benutzer öffnen, „Sperren“ oder „Entsperren“ wählen. Beides wirkt sofort und ohne Rückfrage. Das Sperren beendet alle
Sitzungen des Benutzers.

### Passwort zurücksetzen

1. Benutzer öffnen, „Passwort zurücksetzen“ wählen.
2. Neues Passwort zweimal eintragen, „Sichern“.

Alle Sitzungen des Benutzers werden beendet. Ein gesperrter Benutzer bleibt gesperrt.

## Felder

| Feld | Pflicht | Hinweis |
|---|---|---|
| Benutzername | ja | 3 bis 64 Zeichen, keine Leer- oder Steuerzeichen; nach dem Anlegen nicht änderbar |
| Passwort | ja | Mindestlänge laut Servereinstellung (`TALVIX_PASSWORD_MIN_LENGTH`), höchstens 72 Byte; Umlaute und Sonderzeichen zählen mehrfach |
| Passwort wiederholen | ja | muss genau übereinstimmen, auch Leerzeichen am Rand zählen |
| Zugeordnet | nein | „Ja“ oder „Nein“ |
| Rolle, Beschreibung | – | Anzeige |
| Gültig ab, Gültig bis | – | Anzeige; leer bei „Gültig bis“ heißt unbefristet |
| Status | – | Aktiv, Gesperrt oder Gelöscht |
| Letzte Anmeldung | – | siehe Grenzen |
| 2FA | – | Ja, wenn die Zwei-Faktor-Anmeldung aktiv ist |
| Angelegt am, Geändert am | – | Anzeige |

## Meldungen

| Meldung | Bedeutung |
|---|---|
| Benutzer … ist bereits vorhanden | Anderen Benutzernamen wählen |
| Passwort: mindestens … Zeichen / Passwort ist zu lang | Länge anpassen |
| Die Passwörter stimmen nicht überein | Beide Felder neu ausfüllen |
| Rolle … ist nicht vorhanden | Die Rolle gibt es in diesem Mandanten nicht; Maske neu öffnen |
| … wird gerade von einem anderen Benutzer bearbeitet | Später erneut versuchen |
| Der Benutzer wurde inzwischen geändert | Zurückgehen und den Benutzer neu öffnen; es wurde nichts gespeichert |
| Eigene Rollen können nicht entzogen werden | Ein anderer Verwalter muss das tun |
| Keine Berechtigung (…) | Das genannte Recht fehlt |

## Rechte

Nötig sind `transaction/SU01 execute` und für alles in `SU01` `user/* display`. Zusätzlich:

| Funktion | Recht | Audit-Eintrag |
|---|---|---|
| Anlegen | `user/* create`, mit Rollen auch `role/* change` | `create` |
| Rollen ändern | `role/* change` | `assign_user`, `unassign_user` je Rolle |
| Sperren, Entsperren | `user/* lock` | `lock`, `unlock` |
| Passwort zurücksetzen | `user/* change` | `reset_password` |

Funktionen ohne Recht werden nicht angeboten; beim Ausführen prüft der Server erneut. Passwörter stehen nie im
Audit-Log, in Meldungen oder in zurückgelieferten Masken.

**Weitreichende Rechte:**

- `user/* change` erlaubt, das Passwort jedes anderen Benutzers des Mandanten zu setzen, auch das eines Verwalters. Wer es
  hat, kann sich danach als dieser Benutzer anmelden, sofern keine 2FA aktiv ist. `bootstrap` gibt es der Rolle
  `FULL_ACCESS`.
- `role/* change` erlaubt, jede Rolle zu vergeben, auch `FULL_ACCESS` und auch an sich selbst.

Beide Rechte nur an Verwalter vergeben.

## Grenzen

- Niemand kann sich hier selbst sperren, sich Rollen entziehen oder das eigene Passwort zurücksetzen. Das eigene
  Passwort ändert jeder unter „System → Passwort ändern“ (Audit-Eintrag `change_password`).
- Benutzer mit Status „Gelöscht“ sind nur anzeigbar. Löschen, Umbenennen und 2FA zurücksetzen sind nicht möglich.
- Gültigkeitszeiträume von Rollen werden angezeigt, lassen sich aber nicht eingeben.
- Die Rollentabelle zeigt höchstens 500 Rollen.
- „Letzte Anmeldung“ erfasst nur Anmeldungen mit Passwort ohne 2FA. Bei Anmeldung mit 2FA, OIDC oder LDAP bleibt der Wert
  unverändert.
- Ein neu gesetztes Passwort gilt auch bei Benutzern, die sich sonst über OIDC oder LDAP anmelden; sie können sich dann
  zusätzlich mit Passwort anmelden.
- API-Schlüssel eines Benutzers bleiben beim Zurücksetzen des Passworts gültig.
- `SU01` löst keine Webhooks aus (`user.created`, `user.locked`, `user.unlocked`); das tut nur die REST-Schnittstelle.
