# Lizenz verstehen und anfragen

**Deutsch** · [English](docs/en/LICENSING.md)

> [!WARNING]
> Entwurf. [LICENSE](LICENSE) und diese Seite sind nicht juristisch geprüft und keine Rechtsberatung. Eine Prüfung durch eine
> Fachperson wird empfohlen, vor allem zu Urheberrecht (UrhG), AGB-Recht (§§ 305 ff. BGB) und Datenschutz (DSGVO).

Diese Seite erklärt die [LICENSE](LICENSE). Bei Abweichungen gilt die LICENSE.

| Wer | Bedingungen |
|---|---|
| Privatpersonen: selbst betreiben, lernen, Homelab | kostenlos, ohne Anfrage |
| Unternehmen, Selbständige, Behörden, Vereine und andere Organisationen | auf Anfrage, gegen Bezahlung, auch für Tests |

Der Quelltext ist einsehbar („source-available“). TALVIX ist keine Open-Source-Software, weil die Lizenz die Art der Nutzung
einschränkt.

## Darf ich …?

| Fall | Erlaubt? |
|---|---|
| TALVIX zu Hause installieren und ausprobieren | Ja |
| TALVIX im Homelab betreiben, auch auf einem selbst gemieteten Server, nur für mich und meinen Haushalt | Ja |
| Mit TALVIX privat Buchhaltung oder ERP-Abläufe lernen | Ja |
| TALVIX als Studentin oder Student für das eigene Lernen oder eine Hausarbeit nutzen | Ja |
| Den Quelltext lesen und für mich ändern | Ja |
| Eine unveränderte Kopie samt LICENSE kostenlos an Freunde weitergeben | Ja, für deren private Nutzung |
| Auf GitHub forken und einen Pull Request stellen | Ja, die LICENSE bleibt im Fork |
| Eine geänderte Fassung außerhalb von GitHub veröffentlichen | Nein, nur mit Freigabe |
| TALVIX in der Schule oder Hochschule im Unterricht oder Labor bereitstellen | Auf Anfrage, für die Einrichtung |
| TALVIX in der Firma testen, auch mit Testdaten und nur kurz | Auf Anfrage, gegen Bezahlung |
| TALVIX nur intern in der Firma nutzen | Auf Anfrage, gegen Bezahlung |
| Mein Gewerbe, meine Praxis oder meinen Nebenerwerb damit verwalten | Auf Anfrage, gegen Bezahlung |
| TALVIX im Verein nutzen, auch gemeinnützig | Auf Anfrage, gegen Bezahlung |
| TALVIX in einer Behörde nutzen | Auf Anfrage, gegen Bezahlung |
| TALVIX für Kunden einrichten, anpassen oder betreiben | Auf Anfrage, gegen Bezahlung |
| TALVIX als Dienst im Internet anbieten (Hosting, SaaS) | Auf Anfrage, gegen Bezahlung |
| TALVIX verkaufen oder in ein Produkt einbauen | Auf Anfrage, gegen Bezahlung |

Ihr Fall fehlt oder ist unklar? Dann vor der Nutzung fragen.

## Lizenz anfragen

1. [Lizenzanfrage auf GitHub](https://github.com/Seven64/talvix/issues/new?template=lizenzanfrage.yml) anlegen. Sie brauchen
   dafür ein GitHub-Konto.
2. **Das Issue ist öffentlich.** Keine vertraulichen Angaben eintragen: keine privaten Kontaktdaten, Preise, Verträge,
   Zugangsdaten oder Geschäftsdaten. Eine allgemeine Beschreibung reicht.
3. Der Rechteinhaber (Inhaber des GitHub-Kontos Seven64) antwortet und klärt bei Bedarf Umfang, Preis, Bedingungen und einen
   vertraulichen Weg für Einzelheiten. Eine Antwortfrist gibt es nicht.
4. **Erst nach der ausdrücklichen Freigabe in Textform nutzen.** Keine Antwort, eine Eingangsbestätigung oder ein geschlossenes
   Issue sind keine Freigabe.
5. Die Freigabe aufbewahren. Sie gilt nur für die genannte Organisation und den genannten Umfang.

### Textbaustein: Anfrage

```text
Wir möchten TALVIX nutzen.

Organisation und Art:     (z. B. Handelsbetrieb, Verein, Hochschule)
Zweck:                    (z. B. Test, interne Nutzung, Betrieb für Kunden)
Umfang:                   (Anzahl Benutzer, Standorte, Installationen)
Zeitraum:                 (von, bis oder unbefristet)
Änderungen am Quelltext:  (ja oder nein, welche)
Weitergabe an Dritte:     (ja oder nein, an wen)

Uns ist bekannt, dass die Nutzung kostenpflichtig ist und wir TALVIX erst nach schriftlicher Freigabe nutzen dürfen.
```

### Textbaustein: Freigabe

Für den Rechteinhaber. Bei größerem Umfang ist ein geprüfter Vertrag sinnvoll.

```text
Freigabe zur Nutzung von TALVIX

Berechtigt:     (Organisation)
Zweck:          (genaue Beschreibung)
Umfang:         (Benutzer, Installationen, Versionen)
Zeitraum:       (von, bis oder unbefristet)
Vergütung:      (Betrag und Fälligkeit)
Änderungen:     (erlaubt oder nicht erlaubt)
Weitergabe:     (nicht erlaubt oder an wen)

Die Freigabe ist einfach und nicht übertragbar. Im Übrigen gilt die LICENSE von TALVIX.

(Datum, Rechteinhaber)
```

## Eigene Verantwortung im Betrieb

- **Datenschutz:** Wer TALVIX betreibt, ist selbst für die Einhaltung der DSGVO verantwortlich, etwa für Rechtsgrundlage,
  Zugriffsrechte, Löschung und Auskunft. Lizenz und Freigabe sagen nichts darüber aus, ob ein Einsatz zulässig ist.
- **Buchhaltung:** Sie ist weder geprüft noch zertifiziert und ersetzt keine Steuerberatung.

## Drittkomponenten

TALVIX nutzt Komponenten mit eigenen Lizenzen, siehe [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Docker lädt beim
Einrichten außerdem Images anderer Anbieter, etwa PostgreSQL, Redis und Caddy. Für sie gelten deren Bedingungen. Das Image
`redis:7-alpine` enthält derzeit Redis 7.4. Diese Version steht laut [Redis](https://redis.io/legal/licenses/) wahlweise unter
RSALv2 oder SSPLv1.

## Beiträge

Mit einem Pull Request räumen Sie dem Rechteinhaber die Rechte aus Ziffer 7 der LICENSE ein. Er darf den Beitrag damit auch in
kommerziell lizenzierten Fassungen verwenden. Sie bleiben Urheber. Wenn Sie das nicht möchten, reichen Sie bitte keinen
Beitrag ein.
