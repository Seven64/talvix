# Lizenz verstehen und anfragen

> [!WARNING]
> Entwurf. [LICENSE](LICENSE) und diese Seite sind nicht juristisch geprüft und keine Rechtsberatung. Eine Prüfung durch eine
> Fachperson wird empfohlen, vor allem zu Urheberrecht (UrhG), AGB-Recht (§§ 305 ff. BGB) und Datenschutz (DSGVO).

Diese Seite erklärt die [LICENSE](LICENSE). Bei Abweichungen gilt die LICENSE.

**Kurz:** Privat, zum nicht-kommerziellen Lernen und im Homelab dürfen Sie TALVIX kostenlos nutzen. Unternehmen und andere
Organisationen brauchen vorher eine schriftliche Freigabe, auch für Tests.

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
| TALVIX in der Schule oder Hochschule im Unterricht oder Labor bereitstellen | Nur mit Freigabe für die Einrichtung |
| TALVIX in der Firma testen, auch mit Testdaten und nur kurz | Nur mit Freigabe |
| TALVIX nur intern in der Firma nutzen | Nur mit Freigabe |
| Mein Gewerbe, meine Praxis oder meinen Nebenerwerb damit verwalten | Nur mit Freigabe |
| TALVIX im Verein nutzen, auch gemeinnützig | Nur mit Freigabe |
| TALVIX in einer Behörde nutzen | Nur mit Freigabe |
| TALVIX für Kunden einrichten, anpassen oder betreiben | Nur mit Freigabe |
| TALVIX als Dienst im Internet anbieten (Hosting, SaaS) | Nur mit Freigabe |
| TALVIX verkaufen oder in ein Produkt einbauen | Nur mit Freigabe |

Ihr Fall fehlt oder ist unklar? Dann vor der Nutzung fragen.

## Lizenz anfragen

1. [Lizenzanfrage auf GitHub](https://github.com/Seven64/talvix/issues/new?template=lizenzanfrage.yml) anlegen. Sie brauchen
   dafür ein GitHub-Konto.
2. **Das Issue ist öffentlich.** Keine vertraulichen Angaben eintragen: keine privaten Kontaktdaten, Preise, Verträge,
   Zugangsdaten oder Geschäftsdaten. Eine allgemeine Beschreibung reicht.
3. Der Rechteinhaber (Inhaber des GitHub-Kontos Seven64) antwortet und klärt bei Bedarf Umfang, Bedingungen und einen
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

Uns ist bekannt, dass wir TALVIX erst nach schriftlicher Freigabe nutzen dürfen.
```

### Textbaustein: Freigabe

Für den Rechteinhaber. Bei größerem Umfang ist ein geprüfter Vertrag sinnvoll.

```text
Freigabe zur Nutzung von TALVIX

Berechtigt:     (Organisation)
Zweck:          (genaue Beschreibung)
Umfang:         (Benutzer, Installationen, Versionen)
Zeitraum:       (von, bis oder unbefristet)
Vergütung:      (keine oder Betrag und Fälligkeit)
Änderungen:     (erlaubt oder nicht erlaubt)
Weitergabe:     (nicht erlaubt oder an wen)

Die Freigabe ist einfach und nicht übertragbar. Im Übrigen gilt die LICENSE von TALVIX.

(Datum, Rechteinhaber)
```

## Ältere Versionen

Die Versionen 0.2.0 bis 0.3.0 erschienen ohne Lizenz. Im README stand, dass noch keine Lizenz festgelegt ist. Ohne Lizenz
bestehen in der Regel nur die gesetzlichen Rechte und die Rechte aus den
[Nutzungsbedingungen von GitHub](https://docs.github.com/en/site-policy/github-terms/github-terms-of-service). Ob sich im
Einzelfall mehr ergibt, ist rechtlich nicht geprüft.

Die LICENSE gilt für jede Version, der sie beiliegt. Nutzen Sie deshalb eine solche Version. Wer eine ältere Version nutzen
möchte, fragt vorher an.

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

## Alternative: PolyForm Noncommercial 1.0.0

Für die juristische Prüfung bietet sich ein Vergleich mit der
[PolyForm Noncommercial License 1.0.0](https://github.com/polyformproject/polyform-licenses/blob/1.0.0/PolyForm-Noncommercial-1.0.0.md)
an, einer veröffentlichten Standardlizenz für nicht-kommerzielle Nutzung. Sie weicht in wichtigen Punkten ab:

| Punkt | TALVIX-Entwurf | PolyForm Noncommercial 1.0.0 |
|---|---|---|
| Private Nutzung, Lernen, Hobby | erlaubt | erlaubt |
| Gemeinnützige Organisationen, Bildungseinrichtungen, öffentliche Forschung, Behörden | nur mit Freigabe | erlaubt, unabhängig von der Finanzierung |
| Geänderte Fassungen weitergeben | nur als GitHub-Fork oder Beitrag | erlaubt |
| Patente | nicht geregelt | eigene Patentlizenz |
| Erster Verstoß | Rechte leben auf, wenn binnen 30 Tagen nach Hinweis behoben | Rechte bleiben, wenn binnen 32 Tagen nach Hinweis behoben |
| Haftung | nach deutschem Recht abgestuft | Ausschluss, soweit gesetzlich zulässig |
| Sprache und Recht | Deutsch, deutsches Recht | Englisch, keine Rechtswahl |

Sie wäre bekannter und leichter zu prüfen, erlaubt aber Organisationen die Nutzung, die hier eine Freigabe brauchen.
