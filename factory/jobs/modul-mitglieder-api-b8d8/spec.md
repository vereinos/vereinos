# Kern: Mitgliederverzeichnis für Module

## Ziel
Module wie Chat (Direktgespräch mit jedem Konto) und Imkerei (Halter und Helfer auswählen) kennen heute nur die Person, die sich gerade anmeldet. Danach holt ein Modul mit der Berechtigung `core.members.read` über den Rückweg die Liste aller aktiven Konten: für jedes Konto das pseudonyme `sub` des Moduls und den Anzeigenamen. Weitere Daten bekommt es nicht.

## Umfang
- **Endpunkt `GET /api/v1/module/members`**, nur über den Rückweg (`http://core:8080`). Der Name folgt `…/module/tiles` usw. und der Berechtigung `core.members.read`. Gemeint sind Personen, die sich am Modul anmelden können, also aktive Konten (mit oder ohne verknüpftes Mitglied), dieselbe Menge, für die es ID-Tokens gibt.
- **Antwort** `200`, `Content-Type: application/json`: `{"members":[{"sub":"…","name":"…"}]}`.
  - `sub` ist dasselbe wie im ID-Token des Moduls: `oidc.Provider.Subject(clientID, accountID)`, also HMAC je Modul, nicht gespeichert.
  - `name` ist `accounts.display_name` (Claim `name`), nicht Vor- und Nachname aus `members`.
  - Sortiert nach `sub`: Die Reihenfolge verrät weder Anlagezeit noch Name.
- **Welche Konten:** nur `disabled_at IS NULL`, wie `Active` in `oidcAccounts`. Ein Status-Feld gibt es nicht. Gesperrte, ausgetretene und gelöschte Konten fehlen einfach. Grund: Das Modul erfährt nicht, *warum* jemand fehlt. Eine Sperre kann heikel sein, etwa eine Ordnungsmaßnahme. „Austritt geplant“ braucht heute kein Modul (siehe Später).
- **Vollständig statt seitenweise:** Bei 5 000 Konten sind das rund 0,7 MB. So bekommt das Modul einen zusammenhängenden Stand ohne Lücken beim Blättern und erkennt Weggefallene durch Abgleich. Bei `since` müsste der Kern Löschmarken speichern, das lehnen wir ab. Stattdessen setzt der Kern ein **starkes `ETag`** (SHA-256 des Antwort-Bodys, base64url gekürzt auf 16 Byte, in Anführungszeichen). Bei passendem `If-None-Match` antwortet er `304` ohne Body. `Cache-Control: private, no-cache`.
- **Prüfungen**, in dieser Reihenfolge, Fehlerform wie bei Kacheln (`{"error":"…"}`):
  1. Andere Pfade unter dem Präfix ergeben `404 not_found`.
  2. Anfrage ohne `oidc.ModuleFrom` (nicht über den Rückweg) ergibt `404 not_found`.
  3. Andere Methode als GET/HEAD ergibt `405` mit `Allow`.
  4. Fehlt Basic-Auth, ist sie falsch oder gehört sie zu einem anderen Modul als dem Socket: `401 invalid_client` mit `WWW-Authenticate` (`oidc.VerifyClient` prüft die Bindung schon).
  5. Ohne `core.members.read` im gespeicherten Manifest des Clients: `403 forbidden`.
  6. Jeder Query-Parameter ergibt `400 invalid_request`. Ein späteres `since` wird so von älteren Kernen nie still übergangen.
- **Erteilt** gilt die Berechtigung so wie heute bei Kacheln, Kalender und Postfach. Der Installationsdialog listet die Berechtigungen auf („Mitglieder lesen“). Die Installation (mit frischer Bestätigung) oder `vos-core oidc-client set` speichert das Manifest im OIDC-Client. Das Prüfprotokoll hält das als `oidc.client_set` fest. Ein eigener Zustimmungsschritt kommt nicht dazu.
- **Code:**
  - neues Paket `core/internal/memberdir` (`memberdir.go`, `memberdir_test.go`). Aufbau wie `tiles.ModuleHandler`: Schnittstelle `Clients` mit `VerifyClient` und `Subject`, liest `SELECT id, display_name FROM accounts WHERE disabled_at IS NULL` in einer Abfrage.
  - Konstante `manifest.MembersRead` (statt des Literals in `CorePermissions`).
  - Verdrahtung in `core/cmd/vos-core/memberdir_wiring.go`.
  - Eintrag in der Allowlist `newBackHandler` (`backRoutes.members`). **Nicht** im Haupt-Handler.
- **Doku:**
  - `sdk/kern-erreichen.md`: Tabellenzeile und neuer Abschnitt „Mitgliederverzeichnis“ (Antwort, ETag, empfohlener Abgleich höchstens alle 5 Minuten oder bei Bedarf, Umgang mit fehlenden `sub`).
  - neue Datei `docs/datenschutz/mitgliederverzeichnis.md`.
  - Satz unter „Empfänger“ in `docs/datenschutz/anmeldung.md`.

## Nicht im Umfang
- Änderungen an Chat, Imkerei, `supervisor/backup`, Oberfläche und Übersetzungen.
- E-Mail, Anschrift, Mitglieds- oder Konto-ID, Rollen, Modulrechte je Konto, Ein- und Austrittsdaten.
- Ereignisse (`member.left` o. ä.), `since`, Seiten, Suche.
- Zugriff für Module ohne `ingress` (sie haben keinen Rückweg).

## Akzeptanzkriterien
1. Tabellentest `memberdir`: Modul A mit `core.members.read` und drei Konten, eines davon gesperrt. Ergebnis: `200`, genau zwei Einträge mit nur den Schlüsseln `sub` und `name`. `sub` ist gleich `Provider.Subject("A", accountID)`, die Liste ist nach `sub` sortiert.
2. Test: Modul B bekommt für dieselben Konten andere `sub` als A, keines davon kommt bei A vor.
3. Test: falsches Secret oder fehlende Basic-Auth ergibt `401 invalid_client` mit `WWW-Authenticate`. Die richtigen Client-Daten von B auf dem Rückweg von A ergeben ebenfalls `401`.
4. Test: Ein Manifest ohne `core.members.read` ergibt `403 forbidden`.
5. Test: Eine Anfrage ohne Modul im Kontext ergibt `404`. `POST` ergibt `405` mit `Allow: GET, HEAD`. `?since=x` ergibt `400 invalid_request`. `/api/v1/module/members/x` ergibt `404`.
6. Test: Die zweite Anfrage mit dem `ETag` der ersten in `If-None-Match` ergibt `304` ohne Body. Nach Umbenennen oder Sperren eines Kontos gibt es `200` mit neuem `ETag`.
7. Test: Der Log-Puffer (slog) enthält nach allen Fällen weder ein `sub` noch einen Anzeigenamen noch eine Konto-ID.
8. Verdrahtungstest in `core/cmd/vos-core`: `newBackHandler` leitet `GET /api/v1/module/members` an den Handler weiter. Der Haupt-Handler antwortet auf denselben Pfad nicht mit `200` (`404`).
9. Kein neuer Eintrag im Prüfprotokoll durch Abrufe (Test zählt die Einträge vorher und nachher).
10. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Zwei Schlüssel:** der Socket (`oidc.WithModule`) und das Client-Secret. Ein geleaktes Secret allein reicht aus dem Internet nicht, weil der Endpunkt nur am Rückweg hängt. Ratenbegrenzung und Body-Grenzen kommen vom Rückweg.
- **Pseudonym je Modul:** Zwei Module können Personen nicht über `sub` zusammenführen. Der Anzeigename ist selbst gewählt und darf ein Pseudonym sein. Er ist das einzige Klartextmerkmal und bekannt aus dem ID-Token.
- **Kern speichert nichts Neues:** keine Tabelle, keine Migration, keine Löschfrist im Kern.
- **Pflichten des Moduls** stehen im Verarbeitungsverzeichnis und in `sdk/kern-erreichen.md`: Namen fehlender `sub` beim nächsten Abgleich löschen, außer das Modul hat einen eigenen, dokumentierten Zweck (`/vos/records`). `/vos/erase` gilt weiter.
- **Prüfprotokoll: kein Eintrag je Abruf.** Die entscheidende Handlung ist die Erteilung, und die steht schon als `oidc.client_set` mit Manifest im Protokoll. Ein Eintrag je Abfrage (etwa alle 5 Minuten je Modul) würde das langlebige Protokoll fluten, ohne bei einem Vorfall etwas zu belegen: Ein Modul darf ohnehin jederzeit abrufen. Logs: `Warn` bei Ablehnung mit Modul-ID bzw. `clientForLog` und Grund, sonst `Debug` mit Modul-ID, Anzahl und Status. Nie Personendaten.
- **Rechtsgrundlage** im Verzeichnis: Art. 6 Abs. 1 lit. f DSGVO (Zusammenarbeit im Verein über die vom Verein installierten Module), Betroffene sind alle Personen mit aktivem Konto.

## Vorbild
Pairwise Subject Identifier (OIDC Core §8.1), wie bei der Anmeldung schon umgesetzt. hitobito: Service-Tokens mit eng begrenzter Leseberechtigung für die Personenliste, die der Verein vergibt. Wir übernehmen: Die Berechtigung hängt am Client, gelesen wird nur, nichts personenbezogen über Gruppen hinweg.

## Später
- **Imkerei-Bestandsbuch:** eigener, enger Endpunkt für Name und Anschrift *eines* Halters zum Drucken. Er braucht Zweckbindung, eine eigene Berechtigung, ein Recht des auslösenden Kontos und einen Eintrag im Prüfprotokoll je Abruf. Anschriften speichert der Kern heute noch gar nicht.
- Optionales Feld `leaving` (Austritt eingetragen) oder die Modulrechte je Konto (`vos_rights`), additiv, sobald ein Modul es begründet braucht.
- Ereignis `member.left` bzw. `account.disabled` statt Abgleich, sobald der Ereignisbus steht.
- Genauerer Text der Berechtigung im Installationsdialog („Namen aller Konten sehen“).
- Rückweg für Module ohne `ingress`.
