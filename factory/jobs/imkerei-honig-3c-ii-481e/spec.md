# Imkerei 3c-ii: Honig – Oberfläche, Etiketten, Rückverfolgung als Druck und CSV

## Ziel
Die Imkerin hat seit 3c-i Chargen, Glasarten, Abfüllungen und Rückverfolgung im Backend, kann sie aber nicht bedienen; Fertigware ist im Lager unsichtbar. Danach legt sie in der Oberfläche aus abgeschlossenen Ernten eine Charge an, bestätigt Wartezeit-Konflikte, füllt ab, druckt Etiketten auf A4-Bögen und gibt die Rückverfolgung einer Charge als Druck oder CSV weiter. Nebenbei sehen Helfer an der Ernte keine Losnummer mehr (Befund aus 3c-i).

## Umfang
Konzept `docs/konzept-imkerei-etappe3.md` Abschnitt 5 Nr. 2, 3, 5 (ohne Verkaufsteil), Abschnitt 9 „Druck und CSV“. Backend 3c-i bleibt, bis auf die Punkte unten.

**Backend (`modules/imkerei/internal`)**
- `api/harvests.go`: `honeyLotId`/`honeyLotNumber` nur, wenn `Harvest.Role == OWNER` (Liste, Einzelabruf und Antworten der schreibenden Aufrufe; dort die Rolle tatsächlich lesen, nicht `''`), sonst `null`. Neu für alle mit Lesezugriff: `inLot: boolean` (ohne Kennung oder Nummer), damit die Oberfläche „Wiedereröffnen“ auch bei Helfern korrekt ausblendet.
- `GET /api/honey/lots/{id}/labels?filling=&format=&count=&skip=&origin=&extra=` – Etikettenbogen als Druckseite. Annahmen: `format` ∈ `70x37`, `70x42`, `63x38`, `105x74` (Bogenmaße aus Stockkarte `label-formats.ts`), `count` 0–1000 (Vorgabe Gläser der Abfüllung), `skip` 0 bis Etiketten je Bogen − 1, `origin` bis 60 (Vorgabe „Deutschland“/„Germany“), `extra` bis 80; Steuer-/Bidi-Zeichen oder unbekanntes Format → `400`; Abfüllung muss zur Charge gehören, sonst `404`.
- **Etiketten-Vorlage** als eigene, klar abgegrenzte Datei `ui/honeylabels.go` (+ `honeylabels.css`, `html/template`, Texte de/en wie `recordCatalog`, Sprache über `ui.Lang(r)`). Inhalt als Annahme R1–R3: Verkehrsbezeichnung (Sorte, „Honig“ davor, wenn der Name es nicht enthält), Nettofüllmenge in g mit Ziffernhöhe nach Füllmenge (2/3/4/6 mm wie Stockkarte), „mindestens haltbar bis“ + MHD, Los als „L <Losnummer>“, Ursprungsland, Name und Anschrift aus den Betriebsdaten (`KeeperProfile`, eigene Person), optionale Zusatzzeile. Fehlen Betriebsdaten oder hat die Charge unbestätigte Konflikte: Hinweis nur am Bildschirm (`@media print` ausgeblendet).
- `GET /api/honey/lots/{id}/trace/print` und `…/trace/csv` – Rückverfolgung (`Store` Trace aus 3c-i) als Druckseite (`ui/honeytrace.go`) und CSV (UTF-8 mit BOM, CRLF, `csvText`-Formelschutz, eine Zeile je Volk × Behandlung bzw. je Abfüllung, Spalte „Art“). Kopf: Losnummer, Sorte, Menge, Erstellt-Zeitpunkt in `VOS_TIMEZONE`.
- Alle drei Routen `apiRight(RightWrite, …)`, CSP `default-src 'none'; style-src 'sha256-…'`, `no-store`, `nosniff` wie `RenderMedicineRecord`. Keine Losnummer, Sorte oder Name in Logs.

**Oberfläche (`web/imkerei`)**
- Navigation „Honig“ `/honey` (nur mit `imkerei.staende.schreiben`). `/honey`: offene Chargen (Losnummer, Sorte, Rest kg, Konflikt-Kennzeichen), geschlossene einklappbar, „Neue Charge“. Leerer Zustand: kurze Einführung (Glasart → Charge → Abfüllen) mit „Später“/„Jetzt nicht“.
- Charge anlegen (Dialog): abgeschlossene Ernten ohne Charge an eigenen Ständen (Rolle `OWNER`) wählen, Losnummer aus `GET /api/honey/lot-number` vorgeschlagen, Menge = Summe der Ernten, Gebinde, Wassergehalt mit Ampel. Einstieg auch an der Ernte („Als Charge einlagern“, nur Halterin).
- `/honey/lots/:id`: Daten ändern, schließen, löschen (nur ohne Abfüllung); Ernten mit Stand; Wartezeit-Konflikte rot mit Bestätigungs-Dialog (Notiz 1–500); Abfüllungen mit Löschen; Rückverfolgung als Ansicht mit Links „Drucken“/„CSV“ (neuer Tab, wie Bestandsbuch).
- **Abfüllen** (Dialog): Glasarten mit Anzahl (1–10 Zeilen), Datum, MHD (Vorgabe +2 Jahre), Vorschau der Abbuchungen aus Glasart-Teilen und Lagerbestand (fehlend = Warnung), „Buchen“, danach `stockWarnings` und „Etiketten drucken“. **Nur online:** Knopf ohne Netz deaktiviert mit Grund (`offline-reason`), direkter Aufruf, nie `lib/save.ts`/Warteschlange.
- Etiketten: Formular (Abfüllung, Bogenformat – zuletzt gewähltes in `localStorage`, Anzahl, Leerfelder, Ursprungsland, Zusatzzeile) öffnet die Server-Seite im neuen Tab.
- `/honey/jar-types`: Glasarten anlegen, ändern (Füllgewicht fest bei `inUse`), archivieren, löschen; Teile aus `PACKAGING`/`SUPPLIES`/`OTHER`.
- Lager: Kategorie `HONEY` („Fertigware“) als eigene Gruppe anzeigen (`STOCK_CATEGORIES` ergänzen); je Posten Lose mit Bestand und MHD aus `GET …/items/{id}/lots`; nicht anlegbar; Bewegung von Hand nur Korrektur/Verbrauch mit Los-Auswahl (wie Backend).
- Texte de + en in `src/locales/`; Material-3-Tokens; keine `dangerouslySetInnerHTML`.

**Doku und Version:** README „Honig“ (Oberfläche, Druck, CSV) mit deutlichem Hinweis „Etiketten-Inhalt ist eine Vorlage nach nicht geprüften Annahmen R1–R3 – vor Nutzung prüfen; anpassen in `ui/honeylabels.go`“; README-Tabelle der Oberfläche; `docs/datenschutz/imkerei.md` Satz „An der Ernte sehen Helfer … Losnummer“ ersetzen. Modulversion `2026.11.12`; einen `imkerei`-Eintrag in `packaging/module-images.json` entfernen, falls vorhanden (heute keiner).

## Nicht im Umfang
Verkaufsteil der Rückverfolgung, Preise/Steuersätze an Fertigware (3e), Belege an der Charge (3d), serverseitiges PDF, frei gestaltbare Etiketten-Vorlagen in der Oberfläche, Nährwert-/Zutaten-Angaben, Offline-Abfüllung.

## Akzeptanzkriterien
1. Go-Test: `GET /api/harvests` und `/api/harvests/{id}` liefern `honeyLotId`/`honeyLotNumber` für die Halterin, für Helfer `EDITOR`/`VIEWER` und Gast `null`; `inLot` stimmt für alle. Auch die Antwort von `finalize`/`PUT …/weight` durch die Halterin trägt die Nummer.
2. Go-Test: `…/labels` liefert für jedes der vier Formate `text/html` mit CSP, `no-store`, `nosniff`; Zahl der Etiketten = `count`, `skip` leere Felder vorn, Seitenumbruch je Bogen; Losnummer als „L …“, MHD, Füllmenge, Ursprungsland, Name/Anschrift erscheinen.
3. Go-Test: `…/labels` mit unbekanntem Format, `count` 1001, `skip` ≥ Felder je Bogen oder Bidi-Zeichen in `origin` → `400`; fremde Charge oder Abfüllung einer anderen Charge → `404`; Sorte mit `<script>` erscheint escaped.
4. Go-Test: `…/trace/print` und `…/trace/csv` für eine Charge mit zwei Ernten, Behandlung im Konflikt und gelöschtem Volk; CSV mit BOM, CRLF, Formelschutz (Notiz/Sorte mit `=` beginnt mit `'`), Spalten in de und en.
5. Go-Rollentest: die drei neuen Routen geben Helfer `EDITOR` `404` für fremde Chargen, Sitzungen nur mit „lesen“ oder nur „helfen“ `403`.
6. vitest: Navigation „Honig“ nur mit Schreibrecht; `/honey` listet offene und geschlossene Chargen; leerer Zustand zeigt Einführung, „Jetzt nicht“ blendet sie dauerhaft aus, „Später“ bis zum nächsten Besuch.
7. vitest: Charge anlegen aus zwei abgeschlossenen eigenen Ernten (Ernten geteilter Stände nicht wählbar) übernimmt Losnummer-Vorschlag und Summe; an der Ernte erscheint „Als Charge einlagern“ nur für die Halterin.
8. vitest: Charge mit Konflikt – „Abfüllen“ gesperrt bis zur Bestätigung; Bestätigung mit Notiz schaltet frei.
9. vitest: Abfüllen zeigt Vorschau mit fehlendem Bestand als Warnung, bucht online und zeigt danach `stockWarnings` und „Etiketten drucken“; offline ist „Buchen“ deaktiviert mit Grund, die Warteschlange bleibt leer (Quelltext-Test wie `save-only.test.ts`: kein `POST …/fillings` über `lib/save.ts`/Queue).
10. vitest: Lager zeigt Gruppe „Fertigware“ mit Posten, Losen, Bestand und MHD; „Neuer Posten“ bietet `HONEY` nicht an; Bewegung von Hand an Fertigware nur Korrektur/Verbrauch mit Los.
11. vitest: Glasart anlegen mit Teilen, Füllgewicht bei `inUse` nicht änderbar, archivieren/löschen.
12. `./scripts/check` grün (i18n de+en vollständig, keine festen Farben); `./scripts/browsercheck` für `/honey`, `/honey/lots/:id`, `/honey/jar-types`, `/inventory` ohne Befund bei 360 px und Desktop, hell/dunkel; manuell: Etikettenbogen 70x37 druckt in Chrome mit Rand 0 passend.

## Sicherheit & Datenschutz
- Rechte unverändert: alle Honig-Routen `imkerei.staende.schreiben`, Daten nur `owner_sub` der Sitzung; Helfer sehen keine Charge, jetzt auch keine Losnummer an der Ernte (`/vos/records` `keeperOnly` stimmt damit).
- Druck/CSV nur serverseitig mit `html/template`, strenge CSP; die Oberfläche baut keine HTML-Strings. Name und Anschrift auf Etiketten stammen aus den eigenen Betriebsdaten und werden nicht kopiert oder gespeichert.
- Keine neue Datenart, keine neue Frist; Formularwerte der Etiketten (Format) nur in `localStorage`, ohne Personenbezug. Ursprungsland/Zusatzzeile nur in der URL, nicht gespeichert.
- Abfüllung nie offline (Bestand und Lose brauchen den Server).

## Bedienung
Einführung auf `/honey` mit „Später“/„Jetzt nicht“ (Schlüssel wie bestehende Hinweise des Moduls). Dialoge mit „Abbrechen“; Fehlertexte über `harvest-error`-Muster. Druck/CSV-Links ohne Netz deaktiviert mit Grund. 360 px: Listen einspaltig, Dialoge als Vollbild-Sheet. Alle Texte über i18n (de, en).

## Vorbild
Stockkarte `apps/frontend/src/pages/honey/` (Seite, Chargen-Karte, Abfüll- und Glasart-Dialog) und `print/honey-labels-print.tsx` + `label-formats.ts` (Bogenmaße, Leerfelder, Ziffernhöhe, „Honig“-Präfix) – übernommen fachlich, gerendert aber serverseitig wie das Bestandsbuch (Konzept Abschnitt 9).

## Später
- Verkaufsteil der Rückverfolgung (3e-i), Belege an der Charge (3d).
- Etiketten-Vorlage nach Mensch-Prüfung R1–R3 anpassen (Wortlaut „L“, Mindestschriftgröße, Ursprungsangabe bei Mischungen).
- Eigenes Etiketten-Logo/Gestaltung, weitere Bogenformate, Etiketten auch ohne Abfüllung.
- R4: Sperre von Chargen bis Fristende.
