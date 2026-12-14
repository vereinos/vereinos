# Spenden S4b-iii: Einrichtungs-Assistent, verständliche Schlüssel-Texte, Freigabe

## Ziel
Wer das Modul Spenden hinzufügt, muss heute selbst herausfinden, dass vor der ersten Bestätigung vier Dinge auf `/settings` fehlen. Der Kern zeigt dafür weder Karte noch Stand. Außerdem sprechen mehrere Texte von „Kern“, „Kern-Backup“ und `core.key`, also von Begriffen, die Ehrenamtliche nicht kennen. Danach führt ein Assistent nach `vos-setup.v1` (wie beitraege B4b-ii) durch Vereinsdaten, Beitragsfrage, Sicherung und Bescheid. Die Texte sprechen von „Sicherung“ und „Schlüsseldatei“. Zuletzt geht `spenden` in den Katalog.

## Umfang
- **Manifest** `modules/spenden/module.json`: `provides.setup {"path":"/setup","right":"spenden.einrichten"}`, Version **2026.11.9**. *Annahme:* Der Pfad weicht vom Backlog (`/settings`) ab. `provides.setup.path` erlaubt keine Query, und `/settings` muss als Seite für spätere Änderungen und für Leser (nur `spenden.lesen`) bleiben, wie sie ist. Der Assistent ist deshalb eine eigene Route, so wie `/einrichten` in beitraege.
- **Migration `0006_setup.sql`:** Tabelle `setup` mit genau einer Zeile (`id = 1` per CHECK), `state` (`open|later|dismissed|done`, CHECK) und `updated_at`. Sie enthält keine Konto-Kennung und damit keine personenbezogenen Daten. Fehlt die Zeile, gilt `open`. Der Code steht in der neuen Datei `internal/store/setup.go`.
- **Fortschritt** wird aus den Daten berechnet und ohne Aufruf beim Kern ermittelt (4 Schritte): (1) Vereinsdaten: `club_name`, `club_address`, `tax_office` und `tax_number` gesetzt, wie bei `ErrSettingsIncomplete`. (2) `fee_clause` ist beantwortet. (3) `backup_confirmed_at` ist gesetzt. (4) `ExemptionStatus` ist nicht `missing` und nicht `expired`, wobei als Tag heute in Europe/Berlin gilt.
- **`GET /vos/setup`** (Aufruf-Token, ohne `subject`) liefert `{"contract":"vos-setup.v1","module":"spenden","state","steps":{"done","total":4}}`. Andere Methoden bekommen `405` mit `Allow: GET`. Die Antwort enthält weder Texte noch URL.
- **`GET /api/setup`** (`spenden.einrichten`) liefert `state` und für jeden der 4 Schritte `done`. **`PUT /api/setup {state}`** (`spenden.einrichten`, Origin-/CSRF-Prüfung wie bei den anderen schreibenden Routen) erlaubt nur `later`, `dismissed` und `done`. Alles andere und unbekannte Felder ergeben `400 invalid`. Der Aufruf ist idempotent. „Fertig“ geht auch mit offenen Schritten, die Zusammenfassung nennt dann, was fehlt. Die bestehenden Routen `/api/settings`, `/api/settings/backup-confirmed` und `/api/exemptions` bleiben unverändert und werden genutzt.
- **Oberfläche** `web/spenden/src/pages/setup.tsx` unter `/setup?step=n` mit `SetupWizard` aus `@vereinos/ui`. Formular und Karten aus `settings.tsx` werden als Komponenten wiederverwendet und nicht kopiert. Schritte:
  1. *Vereinsdaten*: das Formular aus `/settings`. „Weiter“ speichert.
  2. *Mitgliedsbeitrag*: die Frage `fee_clause` mit dem bestehenden Hinweis und dem Hilfelink.
  3. *Sicherung*: Häkchen und Hinweis aus der Backup-Karte.
  4. *Bescheid*: Liste und „Bescheid eintragen“, dazu der Hinweis auf die Haftung (R14, bestehender Text `liabilityPlain`/`liability`).
  5. *Zusammenfassung*: Stand je Schritt, Sprung zum Schritt, „Fertig“.

  Menüeintrag „Einrichtung“ und ein Knopf „Einrichtungs-Assistent“ auf `/settings` erscheinen nur mit `spenden.einrichten`. Den Hinweis `donations.setupText` ergänzt ein Link zum Assistenten, falls das Recht da ist, sonst bleibt der Link zu den Einstellungen.
- **Texte entschärfen** (README-Codetabelle und Oberfläche gemeinsam, de/en): `key_unavailable`, `key_changed`, `backup_unconfirmed` in der README-Tabelle und in `error.code.*`, außerdem `banner.key.*`, `donations.setupText` und die Backup-Karte (`settings.backup.*`). Die neuen Begriffe sind „Schlüssel dieser VereinOS-Installation“, „Schlüsseldatei“ und „Sicherung von VereinOS“. Das Wort „Kern“ und `core.key` kommen in diesen Schlüsseln nicht mehr vor. Vorbild ist der Wortlaut, der schon in `issueLock.key_*` steht. Der Häkchen-Satz in README „Texte“ und `docs/hilfe/{de,en}/spenden.md#einstellungen` werden angeglichen, die Hilfe bekommt `#einrichtung` und bleibt bei höchstens 60 Zeilen. Der technische Abschnitt „Datenschlüssel“ der README nennt `core.key` weiter, denn er richtet sich an die Administration.
- README: Abschnitt „Einrichtung“, die neue Route und der Stand-Satz „S4b-iii“.
- Tests: Go für Store, Migration und Handler, `conformtest.Setup` im Test von `internal/api`, vitest für die Seite, Browser-Ablauf `web/e2e/flows/spenden/einrichtung.spec.ts`, der um den Assistenten erweitert wird (Eintrag in `docs/browserpruefung.md`).
- **Freigabe (letztes AK, [R, Mensch]):** Die Zeile `spenden` kommt aus `packaging/unreleased-modules` heraus. Es wird kein Pin von Hand gesetzt, den schreibt der nächste Release. Der Backlog-Eintrag bekommt einen Release-Notes-Hinweis: „Neues Modul Spenden (Zuwendungsbestätigungen); vor der ersten Bestätigung Sicherung samt Schlüsseldatei einrichten“.

## Nicht im Umfang
Stand des Assistenten je Person. „Jetzt nicht“ direkt auf der Kern-Karte. Den Bescheid im Assistenten ändern oder löschen (das bleibt auf `/settings`). Die Option „maschinell ohne Unterschrift“ (R8). Den Kopplungsschlüssel (S6). Andere „Kern“-Texte wie `core_unavailable` (siehe „Später“). Die Kleinkram-Punkte aus S4b-ii. Keine Änderung an Sperrlogik, Muster oder Nummernkreis. Keine Berührung von `modules/finanzen` oder `web/finanzen`.

## Akzeptanzkriterien
1. `vos module validate modules/spenden/module.json` ist mit `provides.setup` grün, und `./scripts/check` ist grün (Version 2026.11.9).
2. `conformtest.Setup` mit `Raw` besteht: `401` ohne Token und mit gefälschtem Token, `405` für `POST`, gültige Antwort ohne `subject`.
3. Tabellentest: Ohne Daten liefert `/vos/setup` `open` mit `{0,4}`. Jeder Schritt einzeln erhöht `done`, und alle vier ergeben `{4,4}`. Ein abgelaufener Bescheid zählt nicht. Fehlt nur die Steuernummer, ist Schritt 1 offen.
4. `PUT /api/setup` mit `later`, `dismissed` oder `done` ändert `state` in `/vos/setup`. `open`, ein unbekannter Wert und ein zusätzliches Feld ergeben `400 invalid`. Ein zweiter gleicher Aufruf liefert dieselbe Antwort.
5. `GET` und `PUT /api/setup` mit nur `spenden.lesen`, `verwalten` oder `bestaetigen` ergeben `403`. Ohne Sitzung kommt `401`. Ein `PUT` ohne passenden Origin wird abgelehnt.
6. Die Migration läuft auf einer Datenbank mit Stand 0005 mit Daten (Spender, Bestätigung) ohne Verlust. `setup` lässt nur `id = 1` und die vier Zustände zu (Test).
7. vitest: Jeder Schritt zeigt „Später“ und „Jetzt nicht“. „Später“ sendet `later`, „Jetzt nicht“ `dismissed` und „Fertig“ `done`, danach geht es mit einer Meldung zu `/`. Während eines Aufrufs sind alle Knöpfe gesperrt. Der Schritt steht in `?step=n`.
8. vitest: Schritt 1 speichert über `PUT /api/settings` mit allen Feldern, und ein `400` bzw. `422 unknown_role` erscheint am Feld. Schritt 2 lässt „Weiter“ ohne Antwort zu, zeigt den Schritt in der Zusammenfassung aber als offen. Schritt 3 sendet `backup-confirmed` erst nach dem Häkchen. Schritt 4 zeigt den R14-Hinweis und einen vorhandenen gültigen Bescheid als erledigt.
9. Menüeintrag, Knopf auf `/settings` und die Seite `/setup` gibt es nur mit `spenden.einrichten`, ohne das Recht kommt der Hinweis „ohne Recht“ (Rechte-Tabelle in `rights.test.tsx`). Ein direkter Aufruf von `/setup` lädt die SPA (Test in `internal/webui`).
10. In de und en kommen „Kern“ und `core.key` in `error.code.key_*`, `error.code.backup_unconfirmed`, `banner.key.*`, `donations.setupText` und `settings.backup.*` nicht mehr vor (vitest). Die README-Codetabelle stimmt mit den Texten überein (`i18n.test.tsx`). `no-fixed-colors.test.ts` ist grün. Die Hilfe de/en hat höchstens 60 Zeilen und den Anker `#einrichtung`.
11. `./scripts/browsercheck spenden` ist grün mit dem erweiterten Ablauf `einrichtung.spec.ts`: Kern-Karte bzw. Menü → Assistent, alle Schritte bei 360 px und am Desktop, hell und dunkel, ohne CSP-Verstöße, Konsolenfehler und axe-Befunde, Fokus nach jedem Schrittwechsel auf der Überschrift. Die übrigen spenden-Abläufe bleiben grün.
12. **[R, Mensch] Vorbedingung:** Der Haken für die VM-Abnahme von S4b-ii (AK 12) steht im Backlog, und der Maintainer hat den Assistenten auf der VM einmal durchgespielt. Erst dann wird `spenden` aus `packaging/unreleased-modules` entfernt (`packaging`-Tests und `./scripts/check` grün, `packaging/write-catalog` führt `spenden`), und der Release-Notes-Hinweis kommt in den Backlog-Eintrag. **Vorschlag:** Dieses AK wird abgetrennt. Der Job merged mit AK 1–11. Die Freigabe wird ein eigener Backlog-Eintrag „Spenden Freigabe“ (eine Zeile plus Notes, ohne Fabrik-Lauf), weil die VM-Abnahme von S4b-ii noch offen ist und der Merge sonst unbestimmt wartet.

## Sicherheit & Datenschutz
- Lesen und Schreiben des Assistenten-Stands brauchen `spenden.einrichten`. Der Server prüft das, die Oberfläche blendet nur aus. `/vos/setup` antwortet nur mit gültigem Aufruf-Token des Kerns.
- `setup` speichert keine Person. Es gibt keinen neuen Eintrag in `/vos/records`, Export und Löschung bleiben unverändert. Zustandswechsel kommen ohne Werte ins Log und brauchen keinen Prüfeintrag. Vereinsdaten, Sicherung und Bescheid schreiben wie bisher `SETTINGS_CHANGED` bzw. `EXEMPTION_CHANGED`.
- Der Fortschritt kommt ohne Kernaufruf aus, damit `/vos/setup` schnell antwortet und der Circuit-Breaker des Kerns nicht anspringt. Modulgrenze: nur `sdk/`.
- Die Freigabe legt das Modul offen in den Katalog. Deshalb kommt sie erst nach R8, R9, R14 (freigegeben) und der VM-Abnahme.

## Bedienung
`SetupWizard` mit „Später“ und „Jetzt nicht“ auf jedem Schritt und dem `hint` „Jederzeit fortsetzen unter Spenden → Einrichtung oder Verwaltung → Module.“ Texte stehen unter `setup.*` in `web/spenden/src/locales/{de,en}`, in der Sprache von Ehrenamtlichen, also ohne `fee_clause`, `core.key` oder „Kern“. Material-3-Tokens, bedienbar mit Tastatur, 360 px und Desktop.

## Vorbild
beitraege B4b-ii (`internal/api/setup.go`, `internal/store/setup.go`, `web/beitraege/src/pages/setup.tsx`): Vertrag, Store und Handler übernehmen wir fast wörtlich. Von YunoHost übernehmen wir Fragen bei der Installation mit Vorgaben, die später auf `/settings` änderbar bleiben. Von OpenJVerein übernehmen wir die Reihenfolge Vereinsdaten und Finanzamt vor dem ersten Beleg.

## Später
- **Spenden Freigabe** (falls AK 12 abgetrennt wird): `spenden` aus `packaging/unreleased-modules` entfernen, Release-Notes, beim ersten Release die geänderte Migration 0002 prüfen (Kleinkram S2b).
- „Kern“ in `core_unavailable`, `coreUnavailable` und im README-Fließtext entschärfen. `state` auf `open` zurücksetzen, wenn ein Update neue Pflicht-Einstellungen bringt.
