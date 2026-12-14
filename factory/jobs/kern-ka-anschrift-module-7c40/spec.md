# Kern K-A: Anschrift für Module (`core.register.address`, `vos-address.v1`)

## Ziel
Die Kassenwartin muss für Zuwendungsbestätigungen heute jede Mitglieder-Anschrift von Hand ins Modul `spenden` tippen, obwohl sie im Kern steht (K4). Danach liest ein Modul mit eigener, ausdrücklich erteilter Zustimmung die Anschriften einzelner Mitglieder per Pseudonym (höchstens 100 je Abruf). Eine Liste aller Anschriften gibt es nicht, und jeder Abruf landet mit Anzahl, aber ohne Inhalt im Prüfprotokoll (Konzept Spenden E5, Job K-A, R15).

## Umfang
- **Recht** `core.register.address` in `core/internal/manifest` (`CorePermissions`, Konstante `RegisterAddress`). Manifest-Regel: geht nur zusammen mit `core.register.read`, sonst Fehler `permissions: core.register.address needs core.register.read`. So hat das Modul Pseudonyme, und Löschung und Auskunft (`erasure_member_modules`) gelten schon.
- **Eigene Zustimmung**, Migration `0053_module_address_consent.sql`: Tabelle `module_address_consents(module_id PK, granted_at, granted_by)`. `POST …/modules/{id}/install` und `…/update` bekommen das optionale Feld `"address_consent": true`. Nennt der gebundene Katalogeintrag das Recht und hat das Modul noch keine Zustimmung, antwortet der Kern ohne dieses Feld mit `409 consent_required`. Ist das Feld gesetzt, legt der Kern die Zeile an, zusammen mit dem Audit-Eintrag `module.address_consented` (Akteur: Person, Ziel: Modul). Auf anderen Wegen, etwa beim Umzug oder über die CLI, entsteht keine Zustimmung. Wird das Modul entfernt oder fällt das Recht bei einem Update weg, löscht der Kern die Zeile.
- **Endpunkt** `POST /api/v1/module/addresses`, nur über den Rückweg. Neues Paket `core/internal/addressdir` nach dem Muster von `structdir`/`memberdir`, mit Anmeldung über `moduledir.Authorize`. Eingehängt wird es dort, wo `structdir` hängt.
- **Pseudonym-Auflösung** wie `modmail.memberOf`: Der Kern berechnet je Abruf die Pseudonyme aller Mitglieder einmal und bildet daraus eine Map. Die Laufzeit hängt deshalb nicht davon ab, ob oder wo ein Pseudonym liegt. Gelesen werden nur `street`, `postal_code`, `city` und `country`.
- **Vertrag** `sdk/contracts/vos-address.v1.json` (Antwort), Doku als neuer Abschnitt „Anschrift“ in `sdk/kern-erreichen.md` und als Zeile in der dortigen Tabelle. Annahme: Es gibt **keinen** Go-Client im sdk, denn im Repo baut jedes Modul seinen Kern-Client selbst (`modules/*/internal/coredir`). `vosconform.Validate("vos-address.v1", …)` reicht zum Prüfen.
- **Verzeichnis des Kerns** (`core/internal/records`): neuer Eintrag `member_address`. **Oberfläche:** `MODULE_PERMISSIONS` in `web/app/src/lib/modules.ts`, i18n de/en, Pflicht-Häkchen im Installations- und im Update-Dialog. Doku in `docs/datenschutz/rueckweg-mitglieder.md`.

## Vertrag vos-address.v1
Anfrage (Basic-Anmeldung mit `client_id:client_secret`, `Content-Type: application/json`, Body höchstens 8 KiB):
```json
{"members": ["<pseudonym>", "…"]}
```
`members`: 1–100 Pseudonyme dieses Moduls (`^[A-Za-z0-9_-]{43}$`), jedes nur einmal. Sonst kommt kein Feld vor.

Antwort `200` (`Cache-Control: no-store`, gleiche Reihenfolge wie in der Anfrage, ein Eintrag je Pseudonym):
```json
{"address_enabled": true,
 "addresses": [
  {"member": "Qm3…", "status": "ok", "address": {"street": "Hauptstr. 1", "postal_code": "09111", "city": "Chemnitz", "country": "DE"}},
  {"member": "Xy9…", "status": "unavailable", "address": null}]}
```
- `address_enabled`: Die Felder Straße, PLZ und Ort sind im Kern alle eingeschaltet. Das ist eine Angabe über den Verein und betrifft keine Person.
- `status: "ok"`: Straße, PLZ und Ort sind eingeschaltet und gefüllt. `street` hat 1–100 Zeichen, `postal_code` 1–10, `city` 1–100. `country` ist ein ISO-3166-1-alpha-2-Code oder `null`, wenn das Feld aus oder leer ist.
- `status: "unavailable"`: Ein Feld ist aus oder leer, das Mitglied ist gelöscht, oder das Pseudonym gehört zu keinem Mitglied (auch das eines anderen Moduls). Einen Grund nennt die Antwort bewusst nicht.
- Schema: `additionalProperties: false` auf jeder Ebene, `maxItems: 100`. Neue Felder bekommen `vos-address.v2`.

| Status | Body | Wann |
|---|---|---|
| 400 | `{"error":"invalid_body"}` | kein JSON, unbekanntes Feld, Text nach dem Objekt |
| 400 | `{"error":"invalid","fields":{"members":"required"\|"too_many"\|"invalid"\|"duplicate"}}` | leer, mehr als 100, Muster verletzt, doppelt |
| 401 | `{"error":"invalid_client"}` | Anmeldung fehlt oder ist falsch |
| 403 | `{"error":"forbidden","rights":["core.register.address"]}` | Recht nicht im Manifest **oder** keine Zustimmung gespeichert |
| 404 | `{"error":"not_found"}` | nicht über den Rückweg |
| 405 | – mit `Allow: POST` | andere Methode, auch `GET` (es gibt keinen Listen-Abruf) |
| 413 / 415 / 429 | `too_large` / `unsupported_media_type` / `rate_limited` | Body über 8 KiB / nicht JSON / allgemeine Grenze des Rückwegs |

Der Kern speichert nichts. Das Modul darf Anschriften nicht zwischenspeichern; es legt sie nur im Beleg ab (bei `spenden` im verschlüsselten Doppel).

## Nicht im Umfang
Name, E-Mail, Telefon und Geburtsdatum über diesen Vertrag; Anschriften von Externen; Zustimmung nachträglich auf der Modulseite erteilen oder widerrufen; Tageskontingent je Modul; Antwort im `vos-testcore`; Nutzung in `spenden` (S2b).

## Akzeptanzkriterien
1. Ein Manifest mit `core.register.address` ohne `core.register.read` wird von `vos module validate` und vom Kern abgelehnt (Tabellentest `manifest`).
2. Install oder Update auf eine Version mit dem Recht ergibt ohne `address_consent: true` die Antwort `409 consent_required`, und es startet kein Job. Mit dem Feld entstehen die Zustimmungszeile und der Audit-Eintrag `module.address_consented` (Test `modules`). Ein Update, bei dem das Recht schon zugestimmt war, braucht das Feld nicht.
3. Hat ein Modul das Recht im Manifest, aber keine gespeicherte Zustimmung, antwortet der Endpunkt `403 forbidden` mit `rights`. Nach Entfernen des Moduls ist die Zeile weg (Test).
4. Ein Mitglied mit Straße, PLZ, Ort und Land ergibt `status: ok` mit genau diesen vier Werten. Ist Land aus oder leer, ist `country` `null` (Tabellentest).
5. `unavailable` mit `address: null` steht für: Straße, PLZ oder Ort ausgeschaltet; ein Wert davon leer; Mitglied gelöscht; fremdes oder unbekanntes Pseudonym. `address_enabled` ist nur `false`, wenn ein Feld aus ist (Tabellentest).
6. Die Antwort hat dieselbe Reihenfolge und Länge wie die Anfrage und besteht `vosconform.Validate("vos-address.v1", …)`. Das Schema liegt in `sdk/contracts` und lehnt zusätzliche Felder ab.
7. Alle Fehlerzeilen der Tabelle oben treten mit genau diesem Status und Body auf; `GET` und `HEAD` ergeben `405` (Tabellentest). Über die öffentliche Adresse antwortet der Kern `404`.
8. Jeder erfolgreiche Abruf schreibt genau einen Audit-Eintrag `module.addresses_read` (Akteur und Ziel: das Modul, `details`: `requested`, `delivered`). Ein Test zeigt, dass Pseudonyme, Namen und Anschriftswerte weder in den Audit-Details noch in den `slog`-Ausgaben vorkommen.
9. Das Verzeichnis des Kerns enthält `member_address` mit Zweck, Rechtsgrundlage, Empfängern und „nicht gespeichert“ in de und en (Test `records`).
10. Im Installations- und im Update-Dialog erscheint bei diesem Recht ein eigenes Häkchen. „Installieren“ bzw. „Aktualisieren“ bleibt deaktiviert (`aria-disabled`), bis es gesetzt ist, und schickt dann `address_consent: true`. Texte gibt es in de und en (vitest).
11. `./scripts/check` und `./scripts/browsercheck --core` laufen grün; `sdk/kern-erreichen.md` beschreibt Pfad, Grenzen und Fehler wie oben.

## Sicherheit & Datenschutz
- Personenbezogen ist nur die Anschrift. Der Kern liest sie bei jedem Abruf neu und speichert sie nicht (Löschfrist 0). Die Zustimmungszeile enthält Modul-ID, Zeitpunkt und Konto-ID der Person in der Administration; sie lebt so lange wie das Modul, der Audit-Eintrag so lange wie das Prüfprotokoll.
- Die Modulgrenze: Anschriften gibt es nur gegen Pseudonyme, die das Modul schon kennt, höchstens 100 je Abruf und nie als Liste. Kern-IDs verlassen den Kern nicht.
- Pseudonyme werden in konstanter Zeit aufgelöst. Dass ein Mitglied gelöscht ist, lässt sich nicht von „Feld leer“ unterscheiden.
- Zweckbindung auf Seiten des Moduls: Es nennt den Zweck in `/vos/records` und speichert Anschriften nur im Beleg. In der Doku ist das Pflicht; technisch prüft der Kern es nicht.
- Missbrauch, etwa alle Pseudonyme aus dem Register durchzuschleusen, ist nicht technisch gesperrt, aber im Prüfprotokoll als Folge von Abrufen mit Anzahlen sichtbar (siehe R15, Punkt 4).

## Bedienung
Kein Assistent, nur eine Ergänzung der bestehenden Dialoge; „Abbrechen“ bleibt wie gehabt. Unter der Rechteliste kommt ein eigener Kasten mit dem Text der Berechtigung und dem Pflicht-Häkchen (i18n `modules.permissions.core_register_address`, `modules.addDialog.addressConsent`). Farben kommen aus den Material-3-Tokens.

## Prüfpunkt R15
Vor dem Merge durch einen Menschen abzuhaken:
- [ ] **Zustimmungstext (de):** „Anschriften von Mitgliedern lesen: Straße, PLZ, Ort und Land einzelner Mitglieder, wenn das Modul einen Beleg ausstellt (etwa eine Zuwendungsbestätigung). Jeder Abruf wird mit Anzahl im Prüfprotokoll vermerkt.“ Häkchen: „Ich erlaube diesem Modul, Anschriften von Mitgliedern zu lesen.“ (en sinngemäß)
- [ ] **Rechtsgrundlage:** Art. 6 Abs. 1 lit. c DSGVO i. V. m. § 10b EStG, § 50 EStDV (das amtliche Muster verlangt die Anschrift des Zuwendenden). Das ist eine Annahme und nicht geprüft. Hilfsweise lit. b (Mitgliedschaft)?
- [ ] **Verzeichnis:** Zweck „Zuwendungsbestätigungen und andere Belege über Module“, Empfänger „installierte Module mit `core.register.address` und Zustimmung“, Speicherung im Kern: keine.
- [ ] **Protokollierung:** Ein Eintrag je Abruf mit `requested`/`delivered` ohne Inhalte reicht als Nachweis. Ein Tageskontingent ist nicht nötig.
- [ ] Umzug oder CLI-Installation ohne Zustimmung führt zu `403`; `spenden` fällt dann auf Eingabe von Hand zurück. Ist das akzeptabel?

## Vorbild
hitobito: Service-Tokens mit getrennten Bereichen je Datenart, damit Kontaktdaten nur mit eigener Freigabe herausgehen. Aus dem eigenen Kern übernehmen wir das Muster von `core.mail.send` (Pseudonym per POST statt Liste) und von `structdir` (Rückweg, Anmeldung, Logs ohne Inhalte).

## Später
Zustimmung auf der Modulseite erteilen und widerrufen; Zustimmung beim Umzug übernehmen; Tageskontingent je Modul; Antwort im `vos-testcore`; K-B „Vereinsdaten für Module“.
