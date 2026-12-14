# Imkerei 3a-ii: Honigernte in der Oberfläche

## Ziel
Imkerinnen und Helfer mit Schreibrolle können die Ernte aus 3a-i bisher nur über die API erfassen. Mit diesem Job starten sie eine Ernte am Stand im Browser, tragen das Gewicht samt Verteilung, Sorte und Wassergehalt ein, sehen Wartezeit-Konflikte deutlich vor dem Abschluss, schließen ab oder eröffnen wieder. Ernten stehen am Stand, am Volk (Verlauf) und in einer Jahresübersicht.

## Umfang
Nur `web/imkerei` (Paket `@vereinos/imkerei`), Doku, Versionen. Kein Go-Code: das Backend (`/api/harvests`, README „Ernten“) bleibt, wie es ist.
- **Typen/Client:** `src/types/harvests.ts` (Formen aus README „Ernten“), `src/lib/harvests.ts` mit reinen Funktionen (Vorbelegung, Summen je Jahr/Stand in kg, Text der Wassergehalt-Einstufung), `lib/api.ts` um `GET/POST/PUT/DELETE /api/harvests…`, `PUT …/weight`, `POST …/finalize|reopen`. Abfrageschlüssel `['harvests', …]`; nach jedem Schreiben werden `['harvests']`, `['actions']`, `['hives']` ungültig.
- **Assistent** `/apiaries/:id/harvests/new` (`src/pages/harvest/harvest-wizard.tsx`, nach Stockkarte `pages/harvest/components/harvest-wizard.tsx`), nur ab `EDITOR` und mit `imkerei.staende.schreiben`. Schritte wie der Ableger-Assistent („Schritt n von 3“, `aria-current`, Fokus auf Überschrift, Zurück/Weiter): 1. **Völker** (aktive Völker des Stands, vorgewählt solche mit Zarge `HONEY`), 2. **Waben je Volk** (ganze Zahl 1–100, vorbelegt mit `frameCount` der Honigzargen, sonst 1), 3. **Datum und Sorte/Tracht** (Datum heute, gesendet als Mittag lokal wie beim Ableger; Sorte optional 1–60, Notiz optional bis 2000). „Ernte anlegen“ sendet `POST /api/harvests` (`apiaryId`, `date`, `harvestHives`, optional `honeyType`, `notes`) und geht mit `replace` zur Ernte.
- **Ernte** `/harvests/:id` (`src/pages/harvest/harvest-detail.tsx`, nach `harvest-detail-page.tsx` und `harvest-weight-field.tsx`): Kopf mit Stand (Link), Datum, Status-Marke. Abschnitte:
  - **Wartezeit-Konflikte** ganz oben, sobald vorhanden: Warnsymbol, Überschrift „Wartezeit läuft noch“, je Konflikt Volk, Mittel, Behandlungstag, „Wartezeit bis“ (letzter gesperrter Tag = `until` − 1 Tag); Container `role="alert"` nur beim ersten Erscheinen, sonst `role="region"` mit Überschrift; Farbe über `error`-Tokens, Bedeutung nie nur über Farbe.
  - **Völker und Waben** (bearbeitbar bis `COMPLETED`: Völker hinzu/weg, Waben ändern → `PUT` mit `harvestHives`; verteilt gesetztes Gewicht neu).
  - **Gewicht** Gesamtgewicht (> 0 bis 100 000) und Einheit `kg`/`g` → `PUT …/weight`; danach Tabelle der Verteilung je Volk (Menge, Prozent, Waben). Volk ohne `hiveId` zeigt `hiveName` mit „(gelöscht)“.
  - **Sorte, Wassergehalt, Notiz** → `PUT` (Wassergehalt 10–30, Schritt 0,1, leer = `null`); Einstufung als Text mit Symbol: „in Ordnung“, „über der Qualitätsgrenze (DIB)“, „über dem Grenzwert der Honigverordnung“.
  - **Aktionen:** „Abschließen“ (ab Gewicht; ohne Gewicht aus, mit Grund). Bei Konflikten fragt ein Bestätigungsdialog (`confirm-dialog.tsx`, Fokus auf „Abbrechen“) „Trotzdem abschließen?“ mit Anzahl der Konflikte (E1: Warnung, keine Sperre). „Wiedereröffnen“ bei `COMPLETED`, solange `honeyLotId` null. „Entwurf löschen“ nur bei `DRAFT`/`IN_PROGRESS` mit Bestätigung.
  - Fehler: `400` zeigt einen festen Text je bekanntem Fall („Ein Volk steht nicht mehr an diesem Stand …“, „Abgeschlossene Ernte zuerst wiedereröffnen“), sonst allgemein; `403` „Keine Berechtigung“, `404` „Nicht gefunden“, `409` „Abgeschlossene Ernten lassen sich nicht löschen“, `0` „Keine Verbindung – erneut versuchen“.
- **Stand** `/apiaries/:id`: Abschnitt **Ernten** (`GET /api/harvests` mit `x-apiary-id`), neueste 5 mit Datum, Status, Gewicht, Völker/Waben, Sorte, Konflikt-Marke (Symbol + Text), Link „Alle Ernten“ (`/harvests?apiaryId=`); ab `EDITOR` Knopf „Ernte starten“.
- **Volk** `/hives/:id`: Abschnitt **Ernten** aus den vorhandenen Aktionen des Volks (`HARVEST`, kein neuer Request): Datum, Menge mit Einheit, Link zur Ernte über `harvestId`, Summe des laufenden Jahres. `HARVEST`-Aktionen in der Aktionsliste sind nicht bearbeitbar/löschbar (Hinweis „Ändern über die Ernte“, Link).
- **Übersicht** `/harvests` (`src/pages/harvest/harvest-list.tsx`, nach `harvest-list-page.tsx`): Jahr wählbar (Standard laufendes Jahr, `startDate`/`endDate` als lokale Jahresgrenzen), optional Stand-Filter aus der URL; je Stand Summe in kg der abgeschlossenen Ernten und Anzahl, darunter die Liste. Offene Entwürfe oben als „Angefangen“ mit „Fortsetzen“.
- **Menü:** Eintrag **Ernten** (`/harvests`, Symbol `chart`, aktiv auf `/harvests…` und `/apiaries/:id/harvests/new`) nach „Lager“, Recht `imkerei.staende.lesen`; Beschriftung ≤ 12 Zeichen (bestehender Test).
- **Ohne Netz:** Ernten nur mit Netz. Begründung: `POST /api/harvests` hat keine Client-Kennung (Wiederholung legte doppelte Ernten an), `finalize`/`reopen` legen Aktionen an bzw. löschen sie, und Konflikte rechnet nur der Server. Ohne Netz sind „Ernte starten“, Speichern, Abschließen, Wiedereröffnen aus, mit Grund über `offline-reason.tsx` („Ernten gehen nur mit Netz.“); nichts wird in IndexedDB oder Schnappschüssen gespeichert, keine neue Befehlsart in `lib/save.ts`.
- **i18n:** alle Texte in `src/locales/{de,en}.json` unter `harvest.*`.
- **Version/Pin:** `modules/imkerei/module.json` 2026.11.5 → 2026.11.6; Eintrag `imkerei` aus `packaging/module-images.json` entfernen bis zur Veröffentlichung (wie 3a-i, CONTRIBUTING „Wann die Modulversion steigt“).
- **Doku:** `modules/imkerei/README.md` („Stand: Etappe 3a-ii“, Seitentabelle unter „Oberfläche“, Hinweis „Ernten nur mit Netz“), `docs/browserpruefung.md` (neuer Ablauf).
- **Browsercheck:** Ablauf `web/e2e/flows/imkerei/ernte.spec.ts` (Schritte aus `steps.ts`): Stand, zwei Völker, Behandlung mit Wartezeit am ersten → Ernte starten → Gewicht 12,4 kg → Wassergehalt 19,0 → Konfliktwarnung sichtbar → Abschließen mit Bestätigung → Ernte am Volk sichtbar → Wiedereröffnen; bei 360 px und Desktop, hell/dunkel, axe ohne Verstöße.

## Nicht im Umfang
Chargen/Abfüllung (3c), Ernte-Entwurf ohne Netz, manuelle Mengen je Volk (Backend verteilt nur nach Waben), Ernten für Gäste (Gästejob 4), Druck/CSV der Ernten, Backend-Änderungen.

## Akzeptanzkriterien
1. vitest: Assistent sendet `POST /api/harvests` genau mit `apiaryId`, `date` (Mittag lokal), `harvestHives` der gewählten Völker und Waben; ohne Volk ist „Weiter“ aus mit Grund; Vorbelegung wählt nur Völker mit Honigzarge.
2. vitest: `PUT …/weight` mit Gewicht und Einheit; danach zeigt die Seite die Verteilung aus der Antwort; Gewicht 0 oder > 100 000 wird nicht gesendet und nennt das Feld.
3. vitest: Bei `withdrawalConflicts` stehen Volk, Mittel, Behandlungstag und „Wartezeit bis“ als Text über den Aktionen; „Abschließen“ öffnet den Bestätigungsdialog, „Abbrechen“ sendet nichts, „Trotzdem abschließen“ sendet `finalize`. Ohne Konflikte kein Dialog.
4. vitest: Wassergehalt-Einstufung erscheint als Text für alle drei Werte und `null`; Heide-Grenzen kommen vom Server (keine eigene Rechnung im Browser).
5. vitest: `COMPLETED` zeigt keine Eingabefelder, „Wiedereröffnen“ sendet `reopen`; `DRAFT` zeigt „Entwurf löschen“, `COMPLETED` nicht.
6. vitest: Rolle `VIEWER` oder fehlendes `imkerei.staende.schreiben` zeigt Ernten nur lesend, keine Schreibknöpfe; `403`/`404`/`409`/`0` zeigen die genannten Texte.
7. vitest: Ohne Netz (`navigator.onLine` falsch) sind alle Schreibknöpfe aus mit Grund; es entsteht kein Eintrag in `commands` und kein Schnappschuss `harvest*`.
8. vitest: Am Volk erscheinen `HARVEST`-Aktionen mit Menge und Link zur Ernte, ohne Bearbeiten/Löschen; Jahressumme stimmt (reine Funktion getestet, kg und g gemischt).
9. vitest: `/harvests` summiert je Stand nur `COMPLETED` des gewählten Jahres in kg; Entwürfe stehen unter „Angefangen“.
10. Menü-Test: „Ernten“ in de/en ≤ 12 Zeichen, aktiv auf `/harvests/x`.
11. Jeder neue Text in `de.json` und `en.json` (bestehender Schlüssel-Test); keine festen Farben (bestehender Token-Test); Knöpfe, Checkboxen und Chips mindestens 48 px.
12. `./scripts/browsercheck --flow imkerei/ernte` Exit 0 (360 px, Desktop, hell/dunkel, CSP, Konsole, axe).
13. `./scripts/check` grün, inkl. `packaging/pins_test.go` mit Version 2026.11.6 ohne `imkerei`-Pin.

## Sicherheit & Datenschutz
Rechte prüft der Server (README „Ernten“, „Rollen“); die Oberfläche blendet nur aus. Konflikte zeigen Helfern auch Behandlungen an anderen Ständen derselben Halterin (gewollt, README). Keine neuen Datenarten, nichts auf dem Gerät, keine Logs mit Namen/Mengen. Sorte und Notiz werden nur als Text gerendert (kein `dangerouslySetInnerHTML`). Notizfeld trägt den Hinweis, keine Personen zu nennen. Kein Zugriff außerhalb von `/api` des Moduls.

## Bedienung
Assistent mit „Später“ (legt nichts an, merkt nichts, zurück zum Stand) und „Jetzt nicht“ auf dem Hinweis „Angefangene Ernte vom <Datum>“ am Stand (blendet ihn für die Sitzung aus; der Entwurf bleibt auf dem Server). Beim Verlassen mit Eingaben fragt der Browser nach. Mobil zuerst, 360 px ohne waagerechtes Scrollen außer in der Verteilungstabelle (eigene Region). Alle Texte über i18n, Material-3-Tokens aus `web/ui`.

## Vorbild
Stockkarte `apps/frontend/src/pages/harvest/` (Wizard, Detail, Gewichtsfeld, Liste) und `docs/docs/user-guide/harvest.md`: Ablauf und Felder übernommen, Dialog-Wizard durch eigene Seite ersetzt (Mobil, Zurück-Taste), Konflikte schon an der Ernte; jede übernommene Datei nennt die Vorlage im Kopf.

## Später
Ernte-Entwurf ohne Netz (braucht Client-`id` und Idempotenz in `POST /api/harvests`), manuelle Mengen je Volk, „Als Charge einlagern“ (3c-ii), Ernten-CSV/Druck, Ernte für Gäste über Freigaben.
