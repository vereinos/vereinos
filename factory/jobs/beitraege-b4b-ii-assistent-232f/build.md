## Runde 1
Status: FERTIG
Commits: cc6f6635 beitraege: setup wizard with settings, creditor and prefix (B4b-ii)
Geändert:
- `modules/beitraege/module.json`: `provides.setup {"path":"/einrichten","right":"beitraege.einrichten"}`, Version 2026.11.8.
- `modules/beitraege/internal/store/migrations/0005_setup.sql`: Tabelle `setup` (CHECK `id = 1`, vier Zustände, `updated_at`, STRICT, ohne Konto) und Spalte `settings.saved_at` (siehe Hinweis 1).
- `internal/store/setup.go` (neu): `Setup` (Zustand + vier Schritte in einer Abfrage, ohne Kern), `PutSetupState` (nur later/dismissed/done, idempotent, `updated_at` ändert sich nur bei Wechsel).
- `internal/store/data.go`: `PutSettings` setzt `saved_at` (einzige Änderung an bestehender Store-Datei, keine Lauf-Dateien von B3a berührt).
- `internal/api/setup.go` (neu): `GET /vos/setup`, `GET/PUT /api/setup`; `server.go`: zwei Store-Methoden im Interface, Route `/vos/setup` mit `vosMethod(GET)`, zwei `/api`-Routen mit `beitraege.einrichten`.
- Tests: `store/setup_test.go` (Schritte tabellengetrieben, Gläubiger allein zählt nicht als Einstellungen, Zustände/Idempotenz, CHECKs, Migration von 0004 in drei Fällen), `api/setup_test.go` (`conformtest.Setup` mit `Raw`, `/vos/setup` je Schritt {0..4,4}, `PUT` gültig/ungültig/idempotent, kein Zustand im Log), `api_test.go` (TestRoles: neue Fälle, `/api/setup` braucht für GET und PUT `beitraege.einrichten`), `store_test.go` (14 Tabellen), `webui_test.go` (`/einrichten?step=3` lädt die Hülle).
- `core/internal/manifest/setup_test.go`: der Test „kein Modul hat provides.setup“ erwartet jetzt den Assistenten der Beiträge (nur Test, keine Kern-Änderung).
- Oberfläche `web/beitraege`: `pages/setup.tsx` (Assistent, 5 Schritte, `?step=n`), `lib/setup.ts` (Regeln vor dem Senden: Zahlenbereiche, Präfix, IBAN-Prüfziffer, Pflichtfelder Gläubiger), `types.ts`/`lib/api.ts`/`api/hooks.ts` (Settings, Creditor, Setup), `lib/rights.ts` (`setup`), `lib/nav.ts` + `app-nav.tsx` (Eintrag „Einrichtung“ mit Symbol `settings` nur mit dem Recht), `app.tsx` (Route), `states.tsx` (`NoAccessPage` mit eigenem Text), `charges.tsx` (Meldung nach Später/Jetzt nicht/Fertig), Locales de/en (`nav.setup`, `setup.*`, Format der Dateien beibehalten), `test/fake-server.ts` (Settings, Gläubiger, Setup, `hold` für gesperrte Knöpfe), `setup.test.tsx` (29 Tests).
- `web/e2e/flows/beitraege/einrichtung.spec.ts` (neu), `steps.ts` (Kommentar: fünf Menüeinträge), `docs/browserpruefung.md` (Zeile `beitraege/einrichtung`), `modules/beitraege/README.md` (Abschnitt Oberfläche „Einrichtung“, API „Einrichtungs-Assistent“, R5 verweist auf den Assistenten, Stand).
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --module beitraege – grün (32/32, `beitraege/einrichtung` in allen vier Ansichten, Bericht .cache/browsercheck/20261123T140121Z im Worktree). Einzeln: vitest web/beitraege 277/277.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
1. **Abweichung von der Spec beim Schritt „Einstellungen“:** „Zeile `settings` vorhanden“ taugt nicht, weil das Modul die Zeile mit den Vorgaben schon beim ersten Start mit Datenschlüssel anlegt (`initKey` schreibt `key_check`) und `PutCreditor` sie ebenso anlegt; der Schritt wäre also praktisch immer „erledigt“. Darum Spalte `settings.saved_at`, die nur `PUT /api/settings` setzt. Die Migration setzt sie für Bestandsdaten, deren Einstellungen ein Präfix haben oder von den Vorgaben abweichen (nur über `PUT /api/settings` möglich); Vorgaben ohne Präfix gelten als „noch nicht gespeichert“. Immer noch nur aus Daten berechnet, `setup` bleibt bei id/state/updated_at.
2. Migration heißt `0005_setup.sql`; nimmt B3a die 0005, beim Merge umnummerieren (auch `TestMigration0005` und die Liste der Migrationen darin sowie `TestSchema` mit 14 Tabellen).
3. Konflikte mit B3a erwartbar in `server.go` (Routenliste, Store-Interface), `api_test.go` (roleCases-Kette) und `store_test.go` (Tabellenzahl) – jeweils nur Zeilen ergänzen.
4. Browserprüfung ohne Datenschlüssel: `PUT /api/settings/creditor` antwortet dort `503 key_unavailable`, darum geht der Ablauf beim Gläubiger „Weiter“ ohne Eintrag; Speichern, `400 invalid` an der Gläubiger-ID, `iban_outside_eea` und die verdeckte IBAN prüft vitest. `scripts/browsercheck` und `vos-testcore` sind unverändert. `key_unavailable` hat einen eigenen Satz unter der Fehlermeldung.
5. „Weiter“ in Schritt 4 speichert das Präfix mit den gespeicherten (nicht den im Schritt 1 getippten) übrigen Einstellungen; leeres Präfix ohne gespeichertes geht ohne Anfrage weiter, ein gespeichertes Präfix lässt sich im Assistenten nicht löschen (Mandate brauchen es).
6. „Später“/„Jetzt nicht“ speichern die Eingaben des aktuellen Schritts nicht (steht im README). Gläubiger „Ändern“ füllt Name/Anschrift/ID vor, die IBAN nie; nach dem Speichern wird das Formular geleert.
7. 400 bei `PUT /api/settings` in Schritt 1 steht als Text am Feld „Ankündigung“ (der Server nennt das Feld nicht); Bereichsfehler prüft die Seite vorher je Feld.
8. Kein Hilfe-Link auf der Seite (es gibt noch keinen Abschnitt in `docs/hilfe/*/beitraege.md`); keine neuen Abhängigkeiten.

## Runde 2
Status: FERTIG
Commits: 16265bcd beitraege: setup help, prefix suggestion, clearer closing messages
Geändert:
- `docs/hilfe/{de,en}/beitraege.md`: neuer Abschnitt „Einrichtung {#einrichtung}“ (fünf Schritte, Gläubiger-ID bei der Bundesbank mit Suchbegriff, Kürzel mit Bedacht wählen, Wirkung von Weiter/Später/Jetzt nicht/Fertig, wo man später ändert). Damit die Seite unter der Grenze von 60 Zeilen aus `hilfe_test.go` bleibt, ist die Liste unter „Beitragssätze“ jetzt ein Satz. Der Inhalt ist gleich.
- `docs/hilfe/hilfe_test.go`: `einrichtung` gehört jetzt zu den Pflichtabschnitten von `beitraege`.
- `web/beitraege/src/pages/setup.tsx`: Hilfe-Link (`HelpLink` → `/hilfe/beitraege#einrichtung`) im Hinweis unter den Knöpfen. Das Kürzel ist mit `suggestPrefix(Name des Gläubigers)` vorbelegt, beim Speichern des Gläubigers in Schritt 3 auch erst dann (nur wenn noch kein Kürzel gespeichert und das Feld leer ist), ohne Gläubiger bleibt es leer. Hinweis „Vorschlag aus dem Namen des Vereins“ und Satz `setup.prefix.lasting`. Nach Validierungsfehlern (vor dem Senden und 400) bekommt das erste Feld mit `aria-invalid` den Fokus, sobald die Knöpfe wieder frei sind. Der `key_unavailable`-Hinweis hat `role="status"`. „Später“, „Jetzt nicht“ und „Fertig“ geben der Sollliste die fehlenden Schritte mit (`location.state.missing`).
- `web/beitraege/src/pages/charges.tsx`: `closedMessage`. „Fertig“ mit offenen Schritten ergibt „Die Einrichtung ist als fertig gemerkt. Es fehlt noch: …“ (Liste über `Intl.ListFormat`). Fehlen Gläubiger oder Kürzel, folgt bei allen drei Zuständen „Ohne Gläubiger und Kürzel der Mandatsreferenz gehen keine Lastschriften.“
- `web/beitraege/src/lib/setup.ts`: `SETUP_PARTS`, `DEBIT_PARTS`, Typen `SetupClosed` und `SetupClosing`, `suggestPrefix` (erstes Wort aus 2–10 Großbuchstaben, sonst die Anfangsbuchstaben der großgeschriebenen Wörter, ohne „e. V.“, Umlaute ohne Punkte).
- Locales de/en: `closed.doneMissing`, `closed.noDebit`, `closed.part.*`, `prefix.lasting`, `prefix.suggested`. In `settings.intro` steht jetzt „passt für die meisten Vereine“. Die Bundesbank-Texte nennen den Suchbegriff. Schritt 2 sagt durchgehend „Beitragssatz“ („kein Beitragssatz hinterlegt“, „Beitragssätze bearbeiten“). Format der Dateien beibehalten.
- `modules/beitraege/internal/api/server.go`: Kommentar vor `routes()` neu umbrochen.
- `modules/beitraege/README.md`: Abschnitt Einrichtung nachgezogen.
- Tests: `setup.test.tsx` mit neuen Fällen: Fertig vollständig bzw. mit nur fehlendem Gläubiger, Lastschrift-Hinweis bei Später/Jetzt nicht/Fertig, Hilfe-Link, Fokus aufs fehlerhafte Feld (vor dem Senden und nach 400), `key_unavailable` als `role=status`, Kürzel-Vorschlag aus gespeichertem und aus in Schritt 3 gespeichertem Gläubiger, leer ohne Gläubiger, `suggestPrefix` tabellengetrieben. In `einrichtung.spec.ts` prüft „Fertig“ die Meldung mit dem fehlenden Gläubiger, und beim falschen Kürzel liegt der Fokus auf dem Feld.
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --module beitraege – grün (32/32, Bericht .cache/browsercheck/ im Worktree, letzter Lauf).
Review-Punkte:
- UX 1 (Hilfe, Link): behoben.
- UX 2 (Kürzel bleibt, steht auf Formularen, Vorschlag): behoben. Der Vorschlag kommt aus dem Namen des Gläubigers, weil das Modul den Vereinsnamen nur dort kennt (kein Kernaufruf). Ohne Gläubiger bleibt das Feld leer.
- UX 3 (Fertig nennt Fehlendes, Jetzt nicht/Später warnen vor Lastschrift): behoben.
- UX 4 (Vorgaben „passt für die meisten Vereine“): behoben.
- UX 5 (Suchbegriff Bundesbank): behoben. Ein Link folgt weiter erst nach Prüfung.
- UX 6 (Satz/Betrag/Beitrag): behoben in Schritt 2 und in der Zusammenfassung. Der Menüeintrag „Sätze“ bleibt, er gehört nicht zum Assistenten.
- UI 1 (Fehler ansagen): behoben über den Fokus aufs erste fehlerhafte Feld. Die Fehlerzeile ist über `aria-describedby` angebunden und wird dadurch vorgelesen. `role=alert` in `Field` habe ich nicht gesetzt, weil die Komponente modulweit genutzt wird.
- UI 2 (Radio-Fokusring): nur Beobachtung, axe grün, keine Änderung.
- UI 3 (`key_unavailable`): behoben mit `role="status"`, wie im Auftrag. `ChangeError` bleibt unverändert.
- Code 1 und 2: keine Änderung nötig (laut Review hinnehmbar). Code 3 (Kommentar `server.go`): behoben.
Hinweise für Reviewer:
1. Ein vorbelegtes Kürzel wird mit „Weiter“ in Schritt 4 gespeichert, das ist so gewollt. „Später“ und „Jetzt nicht“ speichern es nicht.
2. `missing` in der Meldung kommt aus dem frisch geladenen `/api/setup` nach `PUT /api/setup` und fällt sonst auf den Stand der Seite zurück.
3. Im Backend steht nur die Änderung am Kommentar in `server.go`. Für B3a sind keine weiteren Konflikte zu erwarten.
