## Runde 1
Status: FERTIG
Commits:
- 203e3c5c9 Fix red core browsercheck: specs, lead probe, desktop-only button
- c3fc3f509 e2e: follow-ups behind the fixed core flow steps
- d08a2f901 e2e: core flows hold up when run alone

Geändert:
- `web/e2e/src/core.ts`: gemeinsame `withFreshConfirmation` (Re-Auth-Knopf mit `exact: true`, #1), `withPasskey` (sichert den Signaturzähler jetzt auch nach einem Fehler, damit ein roter Ablauf den nächsten nicht mit 401 „geklonter Passkey“ mitreißt), `hasRole`/`ensureRole` über `GET /api/v1/roles` statt GET der Einzel-ID (#7, kein 404 mehr); `ROLE.name` = „Prüfrolle Testverein“ (#4, keine Vorlage, kein Projektsuffix).
- `web/e2e/flows/core/{abkuerzungen,person-aendern,person-einrichten,personenseite,abteilungsleitung,gaeste}.spec.ts`: lokale Kopien der Hilfen entfernt, Import aus `core.ts`.
- `person-einrichten.spec.ts`: Klick auf das aria-disabled „Weiter“ mit `force` (#2); vorgeschlagene Mitgliedsnummer leeren (s. u.).
- `abteilungsleitung.spec.ts`: Listenzeile über „Probe, Clara“ (#3); `addMember` holt Anna mit `status=active` (s. u.).
- `rollen.spec.ts`, `am-computer.spec.ts`: Region `ROLE.name` mit `exact: true` (#4).
- `modul-gaeste.spec.ts`: Recht ohne Namen als `modules.wizard.otherRight`, ID im Abschnitt nicht sichtbar (#5).
- `personen.spec.ts`: statt `toHaveCount(4)` die vier Set-up-Personen einzeln (#6); Abteilungsname auf der Personenseite ist Überschrift Ebene 4 (s. u.).
- `abkuerzungen.spec.ts`: Mitgliedsnummer leeren; Rollenliste mit „abteilungsleitung“ gespielt (Folge von #8, s. u.).
- `web/app/src/pages/admin-departments.tsx`: erst `listRoles`, nur wenn `abteilungsleitung` existiert `scopedOfRole` (#8; 404-Abfangen bleibt für das Rennen „Rolle zwischendurch gelöscht“). Kein Kern-Code.
- `web/app/src/components/desktop-only.tsx`: beide Knöpfe (Kurz- und Langform) `type="button"` (#9).
- Tests: `admin-departments-lead.test.tsx` (Stub für `GET /api/v1/roles`; ohne Rolle kein Aufruf von `…/scoped`), `person-change.test.tsx` und `person-wizard.test.tsx` (Handy, Schritt 3: „Trotzdem in der Desktop-Ansicht öffnen“ bleibt auf Schritt 3 und öffnet „Trotzdem öffnen?“).

Prüfungen:
- `./scripts/check` – grün (letzter Lauf nach dem dritten Commit).
- vitest web/app 128 Dateien / 3029 Tests grün; typecheck app + e2e grün; e2e-Unit 82/82; i18ncheck (in check) grün; `go test ./docs/hilfe/` ok.
- #9 vorher belegt: Die neuen Komponententests schlugen ohne `type="button"` in beiden Assistenten fehl („Schritt 4 von 5“ statt 3). Auch „Person einrichten“ war betroffen; dass dessen Browser-Ablauf am Handy trotzdem grün war, konnte ich nicht klären (vermutlich Timing im echten Browser), der Fix deckt beide ab.

Letzter vollständiger Lauf `./scripts/browsercheck --core` (`.cache/browsercheck/20261209T175321Z`):

| | desktop-dunkel | desktop-hell | mobile-dunkel | mobile-hell |
| --- | --- | --- | --- | --- |
| Abläufe grün | 36/36 (12 nicht gelaufen) | 48/48 | 48/48 | 48/48 |
| Tests | 293 bestanden, 0 gescheitert, 16 nicht gelaufen | | | |
| Konsole/axe/Kontrast | keine Befunde | | | |

Exit 2 nur wegen des Zeitlimits (Playwright `globalTimeout` 600 s): Seit die Abläufe nicht mehr früh scheitern, braucht der Kernlauf etwa 10,5 min; die letzten 12 Abläufe von desktop-dunkel (abmelden, anmelden, person-einrichten, rollen, rollen-gruppen, rundmail, schreibtisch, system, terminal, transport, verarbeitungsverzeichnis, wer-darf-was) liefen nicht. Dreimal reproduziert. Einzelläufe `--flow` (alle vier Projekte, frischer Kern) grün: person-einrichten, rollen, rollen-gruppen, abkuerzungen, abteilungen, person-aendern, personen, abteilungsleitung.

Folgefehler hinter den bisherigen Abbrüchen, behoben (alle nur Specs):
- abteilungsleitung: `GET /api/v1/members?status=all` antwortet einer Leitung mit Geltungsbereich 403 (gewollt, `limitList` im Kern) → `status=active`.
- personen: Abteilungen auf der Personenseite unter „Zugehörigkeit“, Name als `h4` statt `h3`.
- person-einrichten/abkuerzungen (nur sichtbar bei Einzellauf): Alle vier Projekte bekommen dieselbe vorgeschlagene Mitgliedsnummer, außer dem ersten scheitert das Speichern mit `member_number: taken` → Feld leeren. Die Oberfläche zeigt den Fehler dabei korrekt an Schritt 1, kein Produktfehler.
- abkuerzungen: Durch #8 fragt die Seite die echte Rollenliste; ohne Rolle legte der Dialog „Abteilungsleitung“ wirklich aus der Vorlage an (zweites Projekt 409 in der Konsole). Rollenliste wird jetzt mitgespielt.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Größeres, nicht umgebaut: Das Zeitbudget des Kernlaufs (600 s, `web/e2e/playwright.config.ts` `GLOBAL_TIMEOUT_S`, Watchdog 900 s in `scripts/browsercheck`) reicht nicht mehr für alle 4×~48 Abläufe. Entscheidung nötig: Budget anheben (z. B. 900/1200 s) oder Abläufe/Worker umverteilen. Bis dahin endet jeder volle `--core`-Lauf mit Exit 2, obwohl nichts rot ist.
- Kleiner Produkt-Randfall, nicht geändert: Legen zwei Verwaltende gleichzeitig „Abteilungsleitung“ aus der Vorlage an, bekommt der zweite 409 vom `POST /api/v1/role-templates/abteilungsleitung`; ob der Dialog das als „gibt es schon“ behandelt, habe ich nicht geprüft.
- `withFreshConfirmation` hat einen optionalen vierten Parameter `done` (für gaeste.spec.ts, das statt auf `result` eigene Prüfungen wartet).
- `ROLE.id` bleibt `kassenpruefung`, nur der Name ist neu; keine Spec erwartete „Kassenprüfung“ wörtlich für ROLE.
