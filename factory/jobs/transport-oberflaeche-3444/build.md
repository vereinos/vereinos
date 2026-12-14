## Runde 1
Status: FERTIG
Commits: 4d6dcec web: transport wizard under Administration (19b-ii)
Geändert:
- `web/app/src/pages/admin-transport.tsx` (neu): Assistent in vier Schritten (Ziel-Stand, Plan, Freigeben, Fortschritt), „Schritt n von 4“, Überschrift je Schritt mit Fokus, Zurück/Weiter, „Später“/„Jetzt nicht“ (Schritt 4: „Zur Verwaltung“ + Hinweis, dass der Auftrag weiterläuft); laufender Transport öffnet direkt Schritt 4.
- `web/app/src/lib/transport.ts` (neu): `planTransport`, `applyTransport`, `getTransportJobs`, `downloadOwnStand` (Blob, `stand-<host>.json`, Steuer-/Formatzeichen ab U+007F als `\uXXXX`), strenge Parser für Plan und Transport-Aufträge (unbekannte Codes → `failed`), `refusalOf` (inkl. >32 Updates → `too_many_updates` schon im Plan), sessionStorage-Helfer.
- `web/app/src/lib/modules.ts`: `toJobs` überspringt Aufträge mit unbekannter `action` (eine Zeile + Kommentar); `modules.test.ts` mit Fall `transport`/neue Aktion.
- `web/app/src/app.tsx`, `components/destinations.ts`: Route mit `RequireRight` auf `core.transport.apply`, Kachel „Transport“ (`ArrowRightLeft`, Hinweis `admin.home.transport` nennt „System“).
- `web/app/src/lib/help.ts`, `docs/hilfe/{de,en}/transport.md`, `docs/hilfe/hilfe_test.go`: neue Hilfeseite mit `vorbereiten`, `plan`, `freigeben`, `fortschritt`, `fehler`, `kern-update`; Pflichtabschnitte und Seitenliste im Test.
- `web/app/src/locales/{de,en}.json`: Namensraum `transport.*`, `nav.transport`, `admin.home.transport`.
- Tests: `pages/admin-transport.test.tsx` (48 Fälle, AK 1–7, Fake-Timer nur für setInterval), `lib/transport.test.ts` (30), `admin-area.test.tsx` (Kachelzahl 11 → 12).
- `web/e2e/flows/core/transport.spec.ts` + Zeile in `docs/browserpruefung.md` (AK 9; `core/transport` in der Liste der `vos.expectAnswer`-Abläufe).
- `docs/stand.md`: Abschnitt „Transport anwenden“ um die Oberfläche ergänzt, „Später“ gekürzt.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“). `./scripts/browsercheck --core --flow core/transport` – grün (Exit 0), 4/4 Darstellungen; Hinweise (kein Fehler): 2 Ziele < 48 px mobil, beide aus gemeinsamen Komponenten (Sprunglink „Zum Inhalt springen“, Textlink der `HelpLink`). Bericht: `.cache/browsercheck/20261111T123745Z` im WT.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Plan-Body: Die Seite sendet nicht den Rohtext, sondern den mit `JSON.parse` gelesenen Inhalt über `apiCall` (der JSON neu serialisiert). Grund: AK 2 verlangt „kein JSON → Meldung ohne Anfrage“, und `apply` muss den Stand ohnehin als Objekt in `{stand, plan_id}` einbetten; inhaltlich identisch, der Kern prüft wie bisher (`invalid_stand`).
- Die Seite fragt beim Öffnen `GET /api/v1/modules/jobs`; ohne Supervisor kommt `503 supervisor_off` – dann startet der Assistent normal bei Schritt 1 (im browsercheck mit `vos.expectAnswer` angemeldet).
- „Mit der gewählten Datei weitermachen“ führt immer zu Schritt 2 (Plan neu berechnet), auch wenn „Später“ in Schritt 3 gewählt wurde; der gespeicherte Schritt bleibt nur informativ. „Jetzt nicht“, der Start (`202`) und ein erfolgreicher Auftrag löschen den Eintrag in `sessionStorage`.
- `restore_pending` ist kein Code der heutigen Supervisor-Liste; die Spec verlangt Text + Hilfe-Link (`/hilfe/module#starten-anhalten`), deshalb steht er in `TRANSPORT_ONLY_CODES`. Gemeinsame Codes nutzen die Texte `modules.jobCodes.*`.
- Live-Region (`sr-only`, polite) enthält nur Zustandswechsel und das Endergebnis; Liste und Ergebnisbox sind nicht live.
- Nicht angefasst: `core/internal/supervisor`, `admin-modules.tsx`, Kern-Migrationen (0039 bleibt frei).

## Runde 2
Status: FERTIG
Commits: 17d793c web: transport review fixes (19b-ii, round 2)
Geändert:
- `web/app/src/lib/auth-context.tsx`: `signOut` und eine neue Anmeldung (`refresh` mit Wechsel von abgemeldet zu angemeldet, wie bisher `clearLater` für Push) rufen `forgetStored` aus `lib/transport` auf; der „Später“-Eintrag endet so mit der Sitzung, auch nach Ablauf und Neuanmeldung im selben Tab. Kein Import-Zyklus (`transport.ts` importiert nur `auth.ts`, nicht `auth-context.tsx`).
- `web/app/src/pages/admin-transport.tsx`: toter Zweig für Schritte `module_install` in `PlanDetails` entfernt; Hinweis `transport.file.resumeReplace` im Abschnitt „Weitermachen“.
- `web/app/src/locales/{de,en}.json`: `transport.plan.install` entfernt, `transport.file.resumeReplace` neu.
- `docs/hilfe/{de,en}/transport.md`: Abschnitt „Fortschritt“ erklärt kurz, was das Prüfprotokoll ist (wer wann eine Verwaltungsaktion ausgelöst hat, ohne Namen oder Inhalte; Nachweis der Freigabe). Eine Hilfeseite zum Prüfprotokoll gibt es nicht, daher kein Link.
- `web/app/src/pages/admin-transport.test.tsx`: `install_by_hand`-Fälle ohne erfundene `module_install`-Schritte (Link zu den Modulen bleibt geprüft, keine Update-Liste); neu: Abmelden löscht den Eintrag, neue Anmeldung löscht den Eintrag einer früheren Sitzung, Unmount während laufendem Polling (keine weiteren Abfragen nach 10 s Fake-Zeit), Unmount mit hängender Abfrage (deren Signal wird abgebrochen), Hinweistext beim Weitermachen. Gegenprobe: ohne `clearInterval`/`abort()` im Cleanup schlagen beide Unmount-Tests fehl.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, „✓ all checks passed“; Protokoll `.cache/check-r2.log` im WT). vitest `admin-transport.test.tsx`: 52/52 (vorher 48 + 4 neue; Prüfung des Hinweistexts in bestehendem Fall).
Review-Punkte:
- security 1 (Später-Eintrag nach Abmelden): behoben – Löschen beim Abmelden und bei neuer Anmeldung, zwei Tests.
- code 1 (`module_install`-Zweig, `transport.plan.install`): behoben – entfernt, Tests angepasst.
- code 2 (Test Unmount während Polling): behoben – zwei Tests (Intervall, Abort).
- ux 1 (neue Auswahl ersetzt gespeicherte Datei): behoben – Zusatztext + Test.
- ux 2 („Prüfprotokoll“ unklar): behoben – kurze Erklärung in de/en.
- ux 3 (Hostname-Anzeige): laut Auftrag nicht umgesetzt (Folgehinweis).
- ui 1, ui 3: kein Handlungsbedarf laut Review. ui 2 (Zielflächen Sprunglink/HelpLink): laut Auftrag nicht umgesetzt (gemeinsame Komponenten, eigener Backlog-Punkt).
Hinweise für Reviewer:
- Das Löschen bei neuer Anmeldung trifft auch dieselbe Person, deren Sitzung abgelaufen war; das entspricht „endet mit der Sitzung“ und ist der Grund, warum nicht zusätzlich eine Konto-ID gespeichert wird.
- Nicht angefasst: `core/internal/supervisor`, `admin-modules.tsx`, Backlog, `main`.
