# Beiträge B4b-ii: Einrichtungs-Assistent und Einstellungen

## Ziel
Wer als Kassenwart das Modul Beiträge hinzufügt, findet heute keine Oberfläche für Einstellungen, Gläubiger-ID und Präfix der Mandatsreferenz. Bis zum Präfix legt das Modul kein Mandat an (`409 setup_missing`), und der Hinweis zur Bundesbank steht nur im README. Danach führt ein Assistent nach V2 (`provides.setup`, `vos-setup.v1`, `SetupWizard`) durch diese Schritte. „Später“ und „Jetzt nicht“ gibt es immer, und der Kern zeigt Karte und Stand auf dem Schreibtisch und in der Modulübersicht.

## Umfang
- **Manifest** `modules/beitraege/module.json`: `provides.setup {"path":"/einrichten","right":"beitraege.einrichten"}`, Version `2026.11.8`.
- **Migration** `0005_setup.sql` (nächste freie Nummer; nimmt B3a sie zuerst, wird beim Merge auf die nächste umnummeriert): Tabelle `setup` mit genau einer Zeile (`id = 1`), `state` (`open|later|dismissed|done`) und `updated_at`. Ohne Konto-Kennung, also ohne personenbezogene Daten. Fehlt die Zeile, gilt `open`. Code in der neuen Datei `internal/store/setup.go`, die Dateien der Läufe (B3a) bleiben unberührt.
- **Fortschritt** wird aus den Daten berechnet, nicht gespeichert. Es gibt 4 Schritte: (1) Einstellungen gespeichert (Zeile `settings` vorhanden), (2) mindestens ein Beitragssatz, (3) Gläubiger vorhanden, (4) `mandate_prefix` gesetzt. Kein Aufruf beim Kern, damit `/vos/setup` schnell und ohne Kern antwortet.
- **`GET /vos/setup`** (Aufruf-Token wie bei den anderen `/vos`-Endpunkten, ohne `subject`) liefert `{"contract":"vos-setup.v1","module":"beitraege","state":…,"steps":{"done":n,"total":4}}`. Andere Methoden bekommen `405` mit `Allow: GET`.
- **`GET /api/setup`** (`beitraege.einrichten`): `state` und je Schritt `done` (bool) für die Oberfläche.
- **`PUT /api/setup {state}`** (`beitraege.einrichten`, Origin-/CSRF-Prüfung wie die anderen schreibenden Routen): erlaubt sind `later`, `dismissed` und `done`, sonst `400 invalid`. Idempotent. „Fertig“ geht auch mit offenen Schritten, denn Sollliste und Überweiser funktionieren ohne Gläubiger-ID (Konzept Ablauf 1). Die Zusammenfassung nennt, was noch fehlt.
- Die bestehenden Routen `GET/PUT /api/settings` und `PUT /api/settings/creditor` bleiben unverändert und werden genutzt.
- **Oberfläche** `web/beitraege`: Seite `src/pages/setup.tsx` unter `/einrichten` mit `SetupWizard` aus `@vereinos/ui`. Der aktuelle Schritt steht in `?step=n`. Menüeintrag „Einrichtung“ nur mit `beitraege.einrichten`; das ist zugleich der Ort der Einstellungen. Schritte:
  1. *Einstellungen*: anteilige Beiträge (`FULL`/`MONTHS`/`NEXT` als Radiogruppe mit Erklärung), Vorlauf in Bankarbeitstagen (1–10), Frist der Vorabankündigung (1–60, Hinweis: unter 14 Tagen nur, wenn Satzung, Beitragsordnung oder Mandat es vorsehen). „Weiter“ speichert über `PUT /api/settings`.
  2. *Beitragssätze prüfen*: Beitragsarten (`/api/fee-types`) mit aktuellem Satz oder „kein Satz“, dazu ein Link „Sätze bearbeiten“ auf `/rates`. Bearbeitet wird im Assistenten nicht.
  3. *Gläubiger*: Hinweis zur Bundesbank (R5, Text aus dem README in die i18n), Formular Name, Anschrift, Gläubiger-ID, Vereinskonto. Ist ein Gläubiger schon gespeichert, erscheint er mit verdeckter IBAN und dem Knopf „Ändern“. „Weiter“ ohne Gläubiger ist erlaubt.
  4. *Mandatsreferenz*: Präfix (A–Z/0–9, 1–10 Zeichen) mit Vorschau „<Präfix>-1“. Gespeichert wird über `PUT /api/settings`.
  5. *Zusammenfassung*: Stand je Schritt, Sprung zum Schritt, „Fertig“.
- README: Abschnitt Einrichtung. Der R5-Text verweist auf den Assistenten.
- Tests: Go-Tests für Store und Handler, `conformtest.Setup` im Test von `internal/api`, vitest für die Seite, neuer Browser-Ablauf `web/e2e/flows/beitraege/einrichtung.spec.ts` mit Eintrag in `docs/browserpruefung.md`. `vos-testcore` wird nur geändert, wenn der Ablauf es braucht.

## Nicht im Umfang
- Frische Bestätigung für Gläubiger-Änderungen (dafür fehlt eine Kern-API). Es bleibt bei `beitraege.einrichten` mit Prüfeintrag `CREDITOR_CHANGED`.
- Benachrichtigung des Vorstands bei Gläubiger-Änderung, `purpose_template`, Sequenztyp `FRST` (E7).
- Beitragssätze im Assistenten anlegen.
- Stand des Assistenten je Person. „Jetzt nicht“ direkt auf der Karte des Kerns.
- Alles an Einzugsläufen (B3a).

## Akzeptanzkriterien
1. `vos module validate modules/beitraege/module.json` ist grün mit `provides.setup`, und `./scripts/check` ist grün.
2. `conformtest.Setup` mit `Raw` besteht: `401` ohne Token und mit gefälschtem Token, `405` für `POST`, gültige Antwort ohne `subject`.
3. Ohne Daten liefert `GET /vos/setup` `state: open` und `steps {0,4}`. Nach Einstellungen, einem Satz, Gläubiger und Präfix liefert es `{4,4}` (tabellengetriebener Test je Schritt).
4. `PUT /api/setup` mit `later`, `dismissed` und `done` ändert `state` in `/vos/setup`. `open`, ein unbekannter Wert und weitere Felder ergeben `400 invalid`. Ein zweiter gleicher Aufruf liefert dieselbe Antwort.
5. `GET/PUT /api/setup` ohne `beitraege.einrichten` (nur `beitraege.lesen`/`verwalten`) ergibt `403`. Ohne Sitzung kommt `401`, und `PUT` ohne passenden Origin wird abgelehnt.
6. Die Migration läuft auf einer Datenbank mit Stand 0004, ohne Daten zu verlieren. `setup` lässt nur `id = 1` und die vier Zustände zu (CHECK, Test).
7. vitest: Jeder Schritt zeigt „Später“ und „Jetzt nicht“. „Später“ sendet `later`, „Jetzt nicht“ `dismissed`, „Fertig“ `done`. Danach geht es zur Sollliste mit Meldung. Während eines Aufrufs sind alle Knöpfe gesperrt.
8. vitest: In Schritt 1 sendet „Weiter“ `PUT /api/settings` mit den Werten des Formulars, und ein `400` bleibt mit Text am Feld stehen. Schritt 4 lehnt ein Präfix mit Kleinbuchstaben oder Sonderzeichen am Feld ab, bevor gesendet wird.
9. vitest: Schritt 3 zeigt den Bundesbank-Hinweis. Ein vorhandener Gläubiger erscheint mit verdeckter IBAN, und eine ungültige Gläubiger-ID (`400 invalid`) zeigt einen Text am Feld. „Weiter“ ohne Gläubiger geht.
10. Der Menüeintrag „Einrichtung“ und die Seite `/einrichten` erscheinen nur mit `beitraege.einrichten`, ohne das Recht kommt der Hinweis „ohne Recht“ (vitest). Ein direkter Aufruf von `/einrichten` lädt die SPA (Test in `internal/webui`).
11. Alle neuen Texte stehen in `de` und `en` (i18n-Test grün), und es gibt keine festen Farben (`no-fixed-colors.test.ts`).
12. `./scripts/browsercheck --module beitraege` ist grün und enthält `beitraege/einrichtung`: alle Schritte bei 360 px und am Desktop, hell und dunkel, ohne CSP-Verstöße, Konsolenfehler und axe-Befunde. Der Fokus liegt nach jedem Schrittwechsel auf der Überschrift.

## Sicherheit & Datenschutz
- Alle schreibenden Routen brauchen `beitraege.einrichten`. Der Server prüft es, die Oberfläche blendet nur aus. `/vos/setup` antwortet nur mit gültigem Aufruf-Token des Kerns und liefert weder Texte noch URL.
- `setup` speichert keine Personen-Kennung, deshalb gibt es keinen neuen Eintrag in `/vos/records`, und Export und Löschung bleiben unverändert.
- Gläubiger-IBAN: Das Formular sendet sie nur beim Speichern, angezeigt wird sie ausschließlich verdeckt aus `GET /api/settings`. Keine Werte in Logs, auch nicht in `slog` beim Zustandswechsel.
- Modulgrenze: nur Kern-API über `sdk/`. Der Fortschritt kommt ohne Kernaufruf aus.

## Bedienung
- `SetupWizard` mit „Später“, „Jetzt nicht“ und `hint` „Jederzeit fortsetzen unter Beiträge → Einrichtung oder Verwaltung → Module.“
- Texte unter `setup.*` in `web/beitraege/src/locales/{de,en}`, in der Sprache von Ehrenamtlichen, Beträge und Fristen mit Erklärung statt Kürzeln (`proration`, `RCUR` tauchen nicht auf).

## Vorbild
OpenJVerein: Die Gläubiger-ID und die Einstellungen für Lastschrift sind eigene Einstellungsseiten. Wir übernehmen die Reihenfolge Verein/Gläubiger vor Mandat und den Hinweis, dass ohne Gläubiger-ID keine Lastschrift geht. Den Ablauf als Assistent übernehmen wir von YunoHost: die Fragen bei der Installation mit Vorgaben, die man später ändern kann.

## Später
- Frische Bestätigung und Benachrichtigung des Vorstands bei Gläubiger-Änderung (sobald der Kern sie anbietet).
- Beitragssätze direkt im Assistenten anlegen. Prüfung „jede Beitragsart hat einen Satz“ mit Abruf beim Kern.
- `state` zurück auf `open`, wenn ein Update neue Pflicht-Einstellungen bringt.
- Link auf das Antragsverfahren der Bundesbank, sobald die Adresse geprüft ist.
