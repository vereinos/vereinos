# Build: imkerei-bestandsbuch-ui-5407

## Runde 1
Status: FERTIG
Commits: a447954 Add medicine record and keeper data pages to imkerei UI
Geändert:
- `web/imkerei/src/types/records.ts` (neu), `types/index.ts`: `KeeperProfile`, `KeeperProfileInput`, Grenzen 200/500/50 und `RIGHT_PRINT`.
- `web/imkerei/src/lib/nav.ts`: Eintrag `/medicine-records` (Symbol `description`, Recht drucken) als letzter; `activeItem` für `/medicine-records` und alles darunter.
- `web/imkerei/src/lib/permissions.ts`: `print` neben `write`, damit beide Seiten das Recht an einer Stelle prüfen.
- `web/imkerei/src/lib/api.ts`, `api/hooks.ts`: `GET`/`PUT /api/users/keeper-profile`; `useKeeperProfile` (Schlüssel `keys.keeperProfile`, `gcTime: 0`, `enabled` steuert Offline) und `useSaveKeeperProfile` (setzt den Cache und invalidiert ihn).
- `web/imkerei/src/pages/medicine-records.tsx` (neu): Jahresauswahl (`recordYears`: UTC-Jahr bis sechs zurück, nie vor 2000), Druck- und CSV-Link als normale `<a>`, Kurztext zum Drucken, Abschnitt Betriebsdaten, Offline-Zustand.
- `web/imkerei/src/pages/keeper-profile.tsx` (neu): Formular mit zod nach `keeperValue` des Servers (CRLF/CR → LF, Trim, Länge in Codepoints, Steuerzeichen nach Go-`unicode.IsControl`, in der Anschrift außer `\n`), leer → `null`, Hinweis zum Löschen, Speichern/Abbrechen zurück zu `/medicine-records`.
- `web/imkerei/src/app.tsx`: beide Routen.
- `web/imkerei/src/locales/de.json`, `en.json`: alle Texte (`nav.medicineRecords` „Bestandsbuch“/„Records“, `medicineRecords.*`, `keeperProfile.*`, vier `validation.*`).
- Tests: `medicine-records.test.tsx` (neu, 28 Fälle für AK 3–8), `lib/nav.test.ts` (Tabelle, Eintrag, Längentest der Labels), `app-nav.test.tsx` (Rechte und aktiver Eintrag), `sw.test.ts` (Druckansicht/CSV `strategy` null), `test/fake-server.ts` (Route `keeper-profile` mit 403 ohne Recht).
- `modules/imkerei/README.md`: Satz „Seit 2d-iii …“ im Überblick (es gab noch keinen, eingefügt vor „Alles Weitere“, das jetzt nur noch die Tabelle des Bestandsbuchs nennt), Menü und zwei Zeilen in der Tabelle unter Oberfläche, Übergangssatz unter Druckansicht ersetzt.
- `scripts/browsercheck`: Testperson bekommt `imkerei.nachweise.drucken` (der neue Ablauf öffnet das Bestandsbuch; das Recht steht in `provides.rights` des Moduls).
- `web/e2e/flows/imkerei/bestandsbuch.spec.ts` (neu): Menü → Jahr → Links (href, target, download, CSV `text/csv` per `fetch` der Seite) → Druckansicht im neuen Tab ist die Serverseite → Betriebsdaten speichern und lesen. Alle Projekte speichern dieselben Werte, weil sie sich die Testperson teilen.
- `web/e2e/flows/imkerei/grundablauf.spec.ts`: Menü hat jetzt fünf Einträge (vorher prüfte er ausdrücklich, dass „Bestandsbuch“ fehlt, weil die Testperson nicht drucken durfte).
- `docs/browserpruefung.md`: Rechte der Testperson und Zeile für den neuen Ablauf.

Prüfungen:
- `./scripts/check` – grün (Exit 0, zweimal; imkerei 36 Dateien, 903 Tests). Kein sporadisch roter Test.
- `./scripts/browsercheck --flow imkerei/bestandsbuch` – erster Lauf rot, weil `page.request` den Testhost nicht auflöst (`EAI_AGAIN`); umgestellt auf `fetch` in der Seite, danach grün (4/4 Projekte).
- `./scripts/browsercheck` komplett – grün (Exit 0, 81 Tests, alle Abläufe in 4 Projekten). Die Hinweise (Ziele < 48 px, z. B. der Skip-Link, und „axe ungeprüft“) gab es schon vorher, sie sind keine Befunde.

Review-Punkte: – (Runde 1)

Abweichungen von der Spec (begründet):
1. **Grund ohne Netz auf `/medicine-records`:** Die Links zeigen mit `aria-describedby` auf einen eigenen Text „Ohne Netz gibt es weder Druckansicht noch CSV.“ (`medicineRecords.offline`), nicht auf `offline.reason` („Ohne Netz geht Speichern und Löschen nicht.“). Der wäre bei „Druckansicht öffnen“ irreführend. Im Formular nutzt „Speichern“ wie verlangt `offline.reason`. Die Betriebsdaten ersetzt ohne Netz der Text „Die Betriebsdaten werden erst mit Netz geladen.“
2. **Deaktivierte Links** bekommen zusätzlich `role="link"`, denn ein `<a>` ohne `href` hat sonst keine Rolle, und `aria-disabled` würde von Screenreadern nicht angesagt.
3. **Formular ohne Netz geöffnet und ohne Daten im Speicher:** Statt eines leeren Formulars, das wie „keine Betriebsdaten“ aussähe, erscheinen der Grund und „Zurück zum Bestandsbuch“. Wird es mit geladenen Daten offline, bleibt das Formular, und „Speichern“ ist aus (AK 8).
4. **Längentest der Labels (AK 2):** Er prüft alle Einträge außer `nav.treatmentProducts`. „Behandlungsmittel“ (17) und „Treatment products“ (18) sind schon heute länger; das kürzere Label ist eine offene Backlog-Folge aus imkerei-behandlungen-ui-d0e7. Die Ausnahme steht im Test mit diesem Verweis.
5. **Kein `maxLength` an den Feldern:** Der Browser zählt dabei UTF-16-Einheiten und nicht Codepoints wie der Server; außerdem würde er die Längenfehler (AK 6) im echten Gebrauch verdecken. Die Grenze prüft zod und meldet sie am Feld.
6. **Ein Zeilenumbruch** in Name oder Registriernummer lässt sich in ein `<input>` nicht eingeben (der Browser entfernt ihn). Der Test für Steuerzeichen nutzt dort deshalb C1 (`U+0085`) und Tab.

Hinweise für Reviewer:
- Auf 360 px kürzt `<vos-nav>` bei fünf Einträgen „Bestandsbuch“ auf „Bestands…“ (Screenshot `mobile-*/04-…` im Browsercheck), obwohl das Label 12 Zeichen hat. Ebenso „Behandlun…“. Das Label ist von der Spec vorgegeben. Ein kürzeres Label oder ein anderes Verhalten von `nav.v1.js` wäre ein eigener Punkt.
- Seite und Formular laden `keeper-profile` nur mit Recht und Netz. Ohne Recht bekommt man `ForbiddenPage` ohne jede Abfrage; ein 403 des Servers zeigt dieselbe Seite über `ErrorView`.
- Keine Werte in Logs oder `console`, und Fehlertexte nennen keine Werte (Test: 400 zeigt weder den Servertext noch den Namen). Ein Test liest nach Eingabe ohne Netz IndexedDB und `localStorage` komplett aus: weder Name noch Anschrift tauchen dort auf, und die Warteschlange bleibt leer.
- Der Service Worker brauchte keine Änderung: `/api` lässt er schon durch. `sw.test.ts` sichert das jetzt für beide Pfade.
- Parallel läuft imkerei-lager-ui-363a (nav.ts, app.tsx, locales). Konflikte beim Merge sind erwartbar.

## Merge mit main
Status: FERTIG
Commits: 41a6f16 Merge branch 'main' into factory/imkerei-bestandsbuch-ui-5407
Anlass: main enthält imkerei-lager-ui-363a (Seite `/inventory`, Menü „Lager“ statt „Behandlungsmittel“, `nav.treatmentProducts` entfernt, `nav.inventory` neu, Test „Labels ≤ 12 Zeichen“) und imkerei-loeschen-offline-8044.
Konflikte aufgelöst (beide Absichten erhalten):
- `web/imkerei/src/lib/nav.ts`: Menü Stände, Völker, Futtersorten, Lager, Bestandsbuch; `activeItem` mit `/inventory` (auch `/treatment-products`) und `/medicine-records…`.
- `lib/nav.test.ts`: Rechte-Tabelle mit `/inventory` und `/medicine-records`; der eigene 12-Zeichen-Test mit der Ausnahme `nav.treatmentProducts` entfällt (Label in main entfernt, Abweichung 4 aus Runde 1 damit hinfällig). Der 12-Zeichen-Test aus main prüft jetzt alle Einträge mit Lesen, Schreiben und Drucken (5 Labels, inkl. „Bestandsbuch“).
- `app-nav.test.tsx`: Erwartete Einträge mit „Lager“ und „Bestandsbuch“; ohne Leserecht nur „Bestandsbuch“.
- `app.tsx`: Routen `/inventory`, `/medicine-records`, `/medicine-records/keeper-profile`.
- `api/hooks.ts`, `lib/api.ts`, `types/index.ts`, `test/fake-server.ts`: Lager- und Betriebsdaten-Teile nebeneinander.
- `locales/de.json`, `en.json`: `nav.inventory` + `nav.medicineRecords`; Fehlertexte beider Seiten.
- `e2e/flows/imkerei/grundablauf.spec.ts`: `ENTRIES` = Stände, Völker, Futtersorten, Lager, Bestandsbuch.
- `modules/imkerei/README.md`: Stand-Absatz mit 2d-ii-a und 2d-iii, „Alles Weitere“ ohne Lager; Menü-Beschreibung mit Lager und Bestandsbuch; Tabelle mit `/inventory`, `/treatment-products`, `/medicine-records`, `/medicine-records/keeper-profile`.
Prüfungen: `./scripts/check` – grün (Exit 0, beim ersten Lauf, kein sporadisch roter Test). `./scripts/browsercheck` komplett – grün (Exit 0, 85 Tests, 15 Abläufe × 4 Projekte; Hinweise axe ungeprüft 29, Ziele < 48 px 49, keine Befunde).
Hinweise für Reviewer: Auf 360 px hat die Bar jetzt fünf Einträge mit „Lager“ statt „Behandlungsmittel“; der Hinweis aus Runde 1 zu „Behandlun…“ ist damit erledigt, „Bestandsbuch“ kann weiter gekürzt erscheinen.
