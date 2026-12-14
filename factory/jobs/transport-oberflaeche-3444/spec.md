# Transport in der Oberfläche (Betrieb #19b-ii)

## Ziel
Wer Test und Produktion betreibt, kann die Modul-Updates eines Transports heute nur mit `vos stand apply` im Terminal einspielen. Danach führt ein Assistent unter *Verwaltung* durch Ziel-Stand hochladen → Plan ansehen → mit frischer Bestätigung freigeben → Fortschritt je Modul, ganz ohne Kommandozeile. Die zweite Installation bleibt optional; der Kern-Update per apt bleibt Handarbeit und erscheint nur als Hinweis.

## Umfang
- **Seite** `web/app/src/pages/admin-transport.tsx` (neu) unter `/verwaltung/transport` (`TRANSPORT_PATH`), Route in `app.tsx` mit `RequireRight` auf `core.transport.apply`, Kachel in `ADMIN_TILES` (`components/destinations.ts`, Symbol z. B. `ArrowRightLeft`, Hinweis `admin.home.transport`). Eine eigene Seite *Verwaltung → System* gibt es noch nicht; die Kachel heißt „Transport“, der Untertitel nennt „System“ (Annahme, siehe Später).
- **Client** `web/app/src/lib/transport.ts` (neu): `planTransport(text)` → `POST /api/v1/transport/plan` (Rohtext der Datei als Body), `applyTransport(stand, planId)` → `POST /api/v1/transport/apply`, strenge Parser für Plan (`plan_id`, `applicable`, `refusal`, `steps`, `blockers`, `notes`) und für Transport-Aufträge aus `GET /api/v1/modules/jobs` (eigener Parser, liest nur `action: "transport"` mit `steps[]` `{module, from, to, state, code}`), `downloadOwnStand()` → `GET /api/v1/stand` als Datei `stand-<host>.json`. Unbekannte Codes erscheinen als „failed“ wie in `lib/modules.ts`.
- **Assistent, vier Schritte** (Aufbau wie `admin-import.tsx`: Fortschritt „Schritt n von 4“, Überschrift je Schritt bekommt den Fokus, Zurück/Weiter, „Später“, „Jetzt nicht“):
  1. *Ziel-Stand*: Erklärung, Dateiauswahl (`.json`, höchstens 1 MiB, sonst Meldung ohne Anfrage). Darunter „Stand dieser Installation herunterladen“ (nur mit `core.system.read` und `core.roles.read`), damit man auf der Test-Installation die Datei ohne CLI bekommt. Fehler `invalid_stand`/`too_large` am Feld.
  2. *Plan*: Liste „Modul X: von → nach“ (`module_update`), Hinweis „vorher werden alle Module gesichert“; `core_update` nur als Hinweis mit Link auf die Hilfe (`transport#kern-update`); Hindernisse (`blocked`) und Hinweise (`notes`, nur Pfad) mit Text je Code; Ablehnungen `core_update_required`, `install_by_hand` (Link auf Verwaltung → Module), `too_many_updates`, `nothing_to_transport` (Erfolgsmeldung „Produktion hat schon diese Versionen“, kein Weiter).
  3. *Freigeben*: Zusammenfassung, Knopf „Transport starten“ über `useReauth` (Passkey bzw. TOTP, Detailtext nennt die Zahl der Updates). `409 plan_changed` → zurück zu Schritt 2 mit neu berechnetem Plan und Meldung; `409 busy`, `503 supervisor_off|supervisor_unavailable`, `409 too_many_updates` als Meldung im Schritt.
  4. *Fortschritt*: Abfrage alle `JOB_POLL_MS` (2 s) bis der Auftrag endet; je Modul Zustand pending/running/succeeded/failed/skipped mit Code (`catalog_differs`, `not_newer`, `consent_required`, `restore_pending` usw. als Text), Live-Region nur für Zustandswechsel. Nach Erfolg fragt die Seite den Plan mit derselben Datei erneut ab: `nothing_to_transport` → „Transport bestätigt“, sonst „Nicht bestätigt“ mit dem Rest-Plan.
- **Laufender Auftrag:** Öffnet jemand die Seite, während der neueste Transport-Auftrag `running` ist, zeigt sie direkt Schritt 4 (ohne Bestätigung am Ende, wenn die Datei fehlt).
- **„Später“** legt die gewählte Datei (Text) und den Schritt in `sessionStorage` dieses Tabs ab und geht zur Verwaltung; beim Wiederkommen „Mit der gewählten Datei weitermachen“, der Plan wird immer neu berechnet. **„Jetzt nicht“** löscht beides und geht zur Verwaltung. Keine Schreibtisch-Karte, keine Speicherung im Kern; **Kern-Migration 0039 wird nicht gebraucht und bleibt frei.**
- **Unvermeidliche Änderung außerhalb:** `web/app/src/lib/modules.ts` `toJobs` überspringt Aufträge mit unbekannter `action` (heute bricht *Verwaltung → Module* mit `invalid_response`, sobald ein Transport-Auftrag in der Liste steht). Nur diese Zeile plus Test; `admin-modules.tsx` und `core/internal/supervisor` bleiben unberührt (Rücksicht auf signierter-katalog-5643).
- **i18n** Namensraum `transport.*` in `locales/de.json` und `en.json` (andere Sprachen fallen zurück); Recht-Label existiert schon.
- **Hilfe** `docs/hilfe/{de,en}/transport.md` mit Abschnitten `{#vorbereiten}`, `{#plan}`, `{#freigeben}`, `{#fortschritt}`, `{#fehler}`, `{#kern-update}`; `transport` in `HELP_PAGES` (`lib/help.ts`), `HelpLink` auf der Seite. `docs/stand.md` (Abschnitt „Transport anwenden“ um die Oberfläche ergänzen, „Später“ kürzen).
- **Tests:** vitest `admin-transport.test.tsx`, `lib/transport.test.ts`, `lib/modules.test.ts` (Fall `transport`).
- **browsercheck** `web/e2e/flows/core/transport.spec.ts` + Zeile in `docs/browserpruefung.md` (siehe AK 9).

## Nicht im Umfang
Änderungen am Kern (`core/internal/transport`, `supervisor`, `terminal`), Installieren neuer Module im Transport, Kern-Update/-Backup, Abbrechen eines laufenden Auftrags, Rollen und Konfiguration (19d), eine Seite *Verwaltung → System* mit Stand-Ansicht und grafischem Vergleich, Anzeige des Transports in *Verwaltung → Module*.

## Akzeptanzkriterien
1. Ohne `core.transport.apply` fehlt die Kachel, `/verwaltung/transport` zeigt „Keine Berechtigung“ (vitest).
2. Datei > 1 MiB oder kein JSON: Meldung am Feld, keine Anfrage an den Kern (vitest).
3. Plan mit zwei `module_update`-Schritten: Liste „Modul: von → nach“, Backup-Hinweis, „Weiter“ aktiv; jede Ablehnung und jeder Blocker-Code hat einen eigenen Text, kein Weiter zur Freigabe (tabellengetriebener vitest).
4. „Transport starten“ ohne frische Sitzung: `403 reauth_required` öffnet den Bestätigungsdialog, danach wiederholt die Seite `apply` genau einmal mit derselben `plan_id` (vitest mit gemocktem `apiCall`).
5. `409 plan_changed` führt zurück zu Schritt 2 mit neu geladenem Plan und Meldung (vitest).
6. Fortschritt: Auftrag mit Schritten running → succeeded/failed/skipped wird je Modul angezeigt; nach Erfolg und leerem Neu-Plan steht „Transport bestätigt“, bei Fehler der Code-Text und bei `restore_pending` der Link auf die Hilfe `module` (vitest mit Fake-Timern).
7. „Später“ → Seite neu öffnen → „Mit der gewählten Datei weitermachen“ führt zu Schritt 2 mit frisch berechnetem Plan; „Jetzt nicht“ → kein Eintrag in `sessionStorage` (vitest).
8. Ein Transport-Auftrag in `GET /api/v1/modules/jobs` bricht `getJobs` in `lib/modules.ts` nicht mehr (vitest).
9. `./scripts/browsercheck --core --flow core/transport` grün (360 px/Desktop, hell/dunkel, CSP, Konsole, axe): echter Kern ohne Supervisor, Datei mit einem Modul hochladen → Plan zeigt das Hindernis `modules_unknown` (echte Antwort); zweiter Teil mit `page.route` für Plan (zwei Updates), `apply` (202) und Jobs (running, dann succeeded) bis „Transport bestätigt“. „Jetzt nicht“ am Ende.
10. `go test ./docs/hilfe` prüft die neuen Hilfe-Links; `./scripts/check` grün; keine festen Farben (`no-fixed-colors.test.ts`).

## Sicherheit & Datenschutz
Rechte prüft der Kern (`core.transport.apply`, frische Sitzung für `apply`); die Oberfläche blendet nur aus. Stand-Datei und Plan enthalten nur IDs, Versionen, Codes, Konfigurationswerte ohne Geheimnisse und Rollen-Definitionen, keine personenbezogenen Daten (docs/stand.md). Die Datei geht nur an den eigenen Kern, der nichts davon speichert; `sessionStorage` nur nach „Später“, endet mit dem Tab, „Jetzt nicht“ und Erfolg löschen sie. Rollennamen/IDs aus fremden Dateien nur als Text rendern (React), nie als HTML. Keine `console`-Ausgabe von Inhalten. Modulgrenzen unverändert: nur Kern-APIs.

## Bedienung
Assistent mit „Später“ und „Jetzt nicht“ in jedem Schritt außer 4 (dort „Zur Verwaltung“; der Auftrag läuft im Kern weiter, Hinweis dazu). Knöpfe mit `wrapButtonClass`, `aria-disabled` statt `disabled` während Anfragen. Material-3-Tokens aus `web/ui`, alle Texte über i18n (de + en), 360 px ohne waagerechtes Scrollen; Schrittliste als `<ol>` mit `aria-labelledby`.

## Vorbild
YunoHost/Home Assistant: Upgrade-Ansicht mit Zustand je App und Backup vorher. Intern: `admin-import.tsx` (Assistent, Reauth, Später/Jetzt nicht), Auftragsabfrage aus `admin-modules.tsx` (nur gelesen, nicht geändert), `terminal-confirm-dialog.tsx` (Schritt-Texte). Stockkarte: Transportweg Test → Produktion.

## Später
Seite *Verwaltung → System* (Stand ansehen, grafischer Vergleich) mit Transport als Unterpunkt; Schreibtisch-Karte für einen angefangenen Transport; laufenden Transport in *Verwaltung → Module* anzeigen; Abbrechen; `module_install` mit Zustimmung; Kern-Update mit Rollback (19c); Rollen/Konfiguration (19d).
