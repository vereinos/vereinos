# Modulseite gliedern: Reiter, kompakte Karte, Detailseite

## Ziel
Wer im Verein Module verwaltet, findet auf „Verwaltung → Module“ heute eine Technikanzeige: Speicher- und Rechenzeitbalken, Versionen und „Supervisor“-Texte. Der Katalog steckt in einem langen Dialog, und ein laufender Vorgang zeigt nach dem Neuladen die Modul-ID. Danach gibt es drei Reiter mit kompakten Karten und eine Detailseite je Modul, auf der die Technik zugeklappt steht. Laufende Vorgänge erscheinen als ruhige Leiste, und am Handy lässt sich alles lesen.

## Umfang
Nur Oberfläche in `web/app` (bei Bedarf ein kleines Reiter-Bauteil in `web/ui`). Keine Go-Dateien, keine Migration, keine neuen Rechte oder Endpunkte. Genutzt werden nur `getModules`, `getCatalog`, `getJobs` (`startedAt`) und die bestehenden Aktionen.
- `pages/admin-modules.tsx` wird aufgeteilt in Seitenrahmen, `components/module-card.tsx`, `components/module-catalog.tsx` (Reiter „Hinzufügen“), `components/module-updates.tsx` und `components/module-job-bar.tsx`. Die Aufteilung soll die heutigen 1243 Zeilen verkleinern.
- **Reiter** „Installiert (n)“, „Hinzufügen (n)“ und „Updates • n“ (ohne Updates: „Alles ist aktuell.“). Material-3-„primary tabs“ mit Tokens, Tastatur nach dem WAI-ARIA-Tabs-Muster. Der Reiter steht in der Adresse als `?reiter=installiert|hinzufuegen|updates`, Standard ist `installiert`. Zurück funktioniert, ein unbekannter Wert fällt auf den Standard.
- **Seitenkopf:** Die Einleitung beschreibt den Nutzen („Hier fügst du Funktionen für euren Verein hinzu und hältst sie aktuell.“). Daneben stehen ein Symbolknopf „Aktualisieren“ (mit Stand als Tooltip bzw. `aria-label`) und das Menü ⋮ mit „Alle Module sichern …“. Dieser Eintrag führt zur Seite „Datensicherung“ (`BACKUP_PATH`).
- **Kompakte Karte (Installiert):** Name, Zustand-Chip, Kurzbeschreibung `summary` (optional, Sprachwahl wie `name`, ohne Feld keine Zeile), Chip „Nicht von VereinOS“ nur bei Fremdmodulen, **höchstens eine** Hinweiszeile nach Vorrang (gestört/Zustand unbekannt → Anmeldung fehlt mit „Einrichten“ → Update verfügbar mit „Zum Update“ → Einstellungen offen → unfertiges Update/Wiederherstellung), Knöpfe „Öffnen“ und „Einstellungen“. Das Menü ⋮ enthält Details, Sichern, Anhalten/Starten, Aktualisieren (falls angeboten) und Entfernen. Speicher, Rechenzeit, Version und Datum verschwinden von der Karte.
- **Detailseite** `MODULES_PATH/:id` (eigene Route, gleiche `RequireRight` wie die Modulseite): Zurück-Pfeil „Module“, Kopf wie die Karte, Abschnitte „Was das Modul darf“ (Rechte, Gäste, Buchungsvorschläge aus dem Katalog, falls vorhanden), „Rollen“ (vorgeschlagene Rollen mit Link zu Rollen), „Pflege“ (Sichern, Anhalten/Starten, Entfernen …) und **„Technische Angaben“ zugeklappt** (`<details>`): Version, installiert am, Herausgeber, Speicher, Rechenzeit, Datenbank, Internet, „nicht über die Modulverwaltung installiert“. Eine unbekannte ID zeigt „Modul nicht gefunden“ mit Link zurück.
- **Hinzufügen:** Der Katalog steht als Kartenliste im Reiter statt im Dialog: Name, Kurzbeschreibung, Vertrauens-Chip, „Hinzufügen“, „Details ▸“ ausklappbar mit den heutigen Angaben. „Hinzufügen“ öffnet den **heutigen** Bestätigungsinhalt (Anschriften-Häkchen, Fremdanbieter-Warnung, Rollenvorschläge, Passkey) als Dialog nur für dieses Modul. Der Installationsweg bleibt funktional unverändert.
- **Updates:** Liste der Module mit Update und „Ansehen“, das den vorhandenen `module-update-dialog` öffnet. „Zurückgestellt (n) ▸“ zeigt die mit „Jetzt nicht“ zurückgestellten Updates.
- **Vorgangsleiste** über den Reitern, solange ein Auftrag läuft: „<Name> wird hinzugefügt/aktualisiert/gesichert … · seit m:ss · meist 1–2 Minuten“ (Zeit aus `startedAt`, sekündlich). Dazu eine Zeile auf der betroffenen Karte. Den Namen liefert der Katalog, wenn das Modul noch nicht installiert ist; nur ohne Katalog bleibt die ID. Ergebnis- und Fehlermeldungen bleiben wie heute, nur sprachlich überarbeitet.
- **Datensicherung:** Auf `admin-backup.tsx` kommt ein Abschnitt „Alle Module sichern“ mit Knopf, Rückfrage und Passkey (bisherige Logik `backupAllModules`). Er ist sichtbar mit `RIGHT_MODULES_MANAGE`, am Handy gesperrt und gesperrt, solange ein Auftrag läuft (mit Begründung). Von der Modulseite verschwindet der Knopf.
- **Texte:** `modules.*` in `locales/de.json` und `en.json` ohne „Supervisor“, Docker, Image, Digest, Pfade und Befehle im Vordergrund („Modulverwaltung“ statt „Supervisor“). Wo der Grund technisch ist, steht er unter dem aufklappbaren „Für die Person, die den Server betreut ▸“. Entfallene Schlüssel werden entfernt.
- **Handy:** Lesen geht überall (Reiter, Katalog, Updates, Details). Ändern bleibt hinter `useDesktopOnly('modules')`. Statt des großen Kastens steht am Ort ein kurzer Satz („Hinzufügen geht am Computer“). „Öffnen“ und „Einstellungen“ gehen wie heute.
- Hilfe `docs/hilfe/de/module.md` und `docs/hilfe/en/module.md` angepasst (≤ 60 Zeilen), dazu ein Satz in der Hilfe zur Datensicherung. Die browsercheck-Abläufe `core/module-*` und `core/backup` werden angepasst.

## Nicht im Umfang
- Installations-Assistent mit Schritten, Abschluss „Nächste Schritte“, Hervorheben der neuen Karte (eigener Job).
- Fortschrittsphasen vom Supervisor, „Alle aktualisieren“, das Feld `summary` im Kern/SDK (Job „Kurzbeschreibung je Modul“), die Zeile „Sieht: …“ auf der Katalogkarte.
- Änderungen an Rechten, APIs, Supervisor und Modulen.

## Akzeptanzkriterien
1. Die Modulseite zeigt drei Reiter mit Zahlen bzw. Punkt. `?reiter=` wählt den Reiter, Zurück stellt den vorigen wieder her, Pfeiltasten wechseln den Reiter (vitest).
2. Die Karte zeigt Name, Zustand, `summary` nur wenn vorhanden, Fremd-Chip nur bei Fremdmodulen und höchstens eine Hinweiszeile nach dem Vorrang oben. Speicher, Rechenzeit und Version stehen nicht auf der Karte. Das Menü ⋮ enthält Details, Sichern, Anhalten/Starten, Aktualisieren und Entfernen, und jede Aktion funktioniert wie bisher (vitest, tabellengetrieben über die Hinweisfälle; bestehende `admin-modules*.test.tsx` angepasst und grün).
3. `/verwaltung/module/<id>` zeigt die Detailseite. „Technische Angaben“ ist beim Öffnen zugeklappt und enthält Version, Datum, Herausgeber, Speicher, Rechenzeit, Datenbank und Internet. Eine unbekannte ID zeigt „Modul nicht gefunden“. Ohne Recht greift dieselbe Sperre wie bei der Modulseite (vitest).
4. Im Reiter „Hinzufügen“ steht der Katalog. Über „Hinzufügen“, Bestätigung und Passkey wird ein Modul installiert, mit denselben Pflichtangaben wie heute (Anschriften-Zustimmung, Fremdanbieter-Warnung, Rollenvorschläge). Bestehende Installations- und Rollentests bleiben grün.
5. Bei einem laufenden Auftrag erscheint die Leiste über den Reitern mit verstrichener Zeit, dazu die Zeile auf der Karte. Nach dem Neuladen während einer Installation steht der Katalogname, nicht die ID (vitest mit `getJobs`-Antwort und leerer Modulliste).
6. „Alle Module sichern“ steht nur noch auf der Seite „Datensicherung“ und funktioniert dort mit Rückfrage und Passkey. Das Menü ⋮ der Modulseite verweist dorthin (vitest für beide Seiten, `admin-backup.test.tsx` erweitert).
7. In `modules.*` (de und en) kommen „Supervisor“, „Docker“ und „Digest“ nicht im sichtbaren Vordergrundtext vor; Befehle und Pfade stehen nur im aufklappbaren Server-Abschnitt (Test über die Locale-Datei mit Ausnahmeliste der Server-Schlüssel). `scripts/i18ncheck` meldet keine fehlenden Schlüssel.
8. `./scripts/check` ist grün. `./scripts/browsercheck --core` für `core/module-*` und `core/backup` ist grün: bei 360 px ohne waagrechtes Scrollen, Katalog und Details lesbar, Ändern gesperrt mit kurzem Satz, axe ohne Befund, hell und dunkel.

## Sicherheit & Datenschutz
- Keine neuen Rechte. Modulseite und Detailseite verlangen `core.system.read` oder `RIGHT_MODULES_MANAGE` wie heute. Ändernde Aktionen gibt es nur mit `RIGHT_MODULES_MANAGE` am Computer und weiterhin mit Passkey (Reauth). Die APIs prüfen selbst.
- Anschriften-Zustimmung und Fremdanbieter-Warnung bleiben Pflicht vor der Installation und dürfen beim Verschieben nicht entfallen.
- Es kommen keine personenbezogenen Daten dazu. `summary` und `name` werden nur als Text gerendert (kein HTML). Die ID in der Route wird nur gegen die geladene Liste verglichen.
- Keine festen Farben (`no-fixed-colors.test.ts`), CSP unverändert.

## Bedienung
Kein neuer Assistent. Der Update-Dialog behält „Später“ und „Jetzt nicht“. Alle Texte laufen über i18n (de und en). Zustände heißen weiter „läuft“, „angehalten“ und „gestört“, dazu „Zustand unbekannt“ mit Hilfe-Link. Gesperrte Knöpfe werden am Ort mit einem Satz erklärt, statt stumm zu verschwinden.

## Vorbild
Home Assistant (Einstellungen → Add-ons): Übersicht mit Karten, Add-on-Store als eigener Bereich, Detailseite je Add-on mit Info und Protokoll getrennt. Wir übernehmen die Trennung Installiert/Store/Details und die knappe Karte.

## Später
- Installations-Assistent mit Schritten, Fortschritt „Bestätigt/Hinzufügen/Rollen/Fertig“, Abschluss „Nächste Schritte“ mit „Später“/„Jetzt nicht“ (Job 2 aus `ux-vorschlag.md`).
- Zeile „Sieht: …“ auf der Katalogkarte, Fortschrittsphasen vom Supervisor, „Alle aktualisieren“.
