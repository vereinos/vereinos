# DSGVO-Auskunft (Art. 15) als ZIP über Kern und Module (Teil a)
## Ziel
Wer im Verein ein Konto hat, kann heute nicht sehen, was Kern und Module über ihn speichern; der Vorstand muss Auskunftsanfragen von Hand aus jedem Modul zusammensuchen. Danach stößt die Person (oder ein Admin für ein Mitglied) die Auskunft per Knopf an und lädt eine ZIP mit allen Exporten, Dateien und einem lesbaren Bericht (de/en) samt Zwecken und Fristen herunter. Module, die nicht antworten, stehen sichtbar im Bericht.

## Umfang
- **Neues Kern-Paket `core/internal/dataexport`** (keine Migration, kein neuer Tabellenstand): Auftragsverwaltung im Speicher, ZIP-Erzeugung, Bericht. Je Person (Konto bzw. Mitglied) höchstens ein Auftrag (laufend oder abholbereit); global höchstens 2 Aufträge gleichzeitig, weitere warten (Status `queued`).
- **Ablauf asynchron:** `queued` → `running` (Fortschritt `done/total` Schritte: Kern + je Modul) → `ready` oder `failed`. Abholbereit 24 h ab Fertigstellung (`expires_at`), mehrfacher Download in der Zeit erlaubt; danach, nach `DELETE` oder beim Kern-Start wird die Datei gelöscht (Aufräumen stündlich und beim Start: alles in `<data_dir>/exports/` ohne laufenden Auftrag weg). Dateien mit Modus 0600, Verzeichnis 0700, nicht im Backup.
- **Subject je Modul:** pairwise `sub` aus `oidc.Provider.Subject(moduleID, accountID)` – dasselbe, das das Modul bei der Anmeldung sieht. Mitglied ohne Konto: Module werden nicht gefragt, Bericht sagt „Kein Konto – Module kennen diese Person nicht“. Konto ohne Mitglied: Kernteil ohne Mitgliedsdaten.
- **Einsammeln je installiertem Modul** (alle aus der Modulverwaltung, auch gestoppte – die erscheinen dann als nicht erreichbar): `GET /vos/records` (1 MiB) und `GET /vos/export?subject=<QueryEscape>` (32 MiB) über `modcall.Client.Do`, Antworten mit `vosconform.Validate` geprüft, `module` muss zur Modul-ID passen. Für jede Datei aus `files`: `GET /vos/export/files/<PathEscape(id)>?subject=…`; Größe muss `size`, SHA-256 muss `sha256` treffen. Grenzen: je Datei 64 MiB, je Modul 256 MiB Dateien, ZIP gesamt 1 GiB; Überschreitung → Datei/Modul im Bericht als „zu groß“, kein Abbruch des Ganzen.
- **Status je Modul:** `ok`, `unreachable` (Netz/Zeit), `error` (Fehlercode aus `vos-error.v1`, z. B. `unavailable`), `invalid` (Vertrag verletzt), `too_large`, `files_incomplete`. Fehlende `/vos/records` → Daten trotzdem aufnehmen, Bericht nennt „Zwecke/Fristen nicht verfügbar“. Kein stilles Weglassen.
- **`core/internal/modcall` nur ergänzen:** Konstanten `ExportPath`, `RecordsPath`, `MaxExportBody` (32 MiB), `MaxRecordsBody` (1 MiB) und Helfer `ExportTarget(subject)`, `ExportFileTarget(id, subject)`; `Do` bleibt unverändert.
- **Kerndaten der Person** (`core/person.json`): Mitglied (alle Spalten), Konto (Anzeigename, angelegt, gesperrt/Mitglied gelöscht, Passkeys: Name/angelegt/zuletzt benutzt ohne Schlüssel, TOTP ja/nein, verknüpfte externe Anmeldungen: Anbieter ohne Fremd-ID-Geheimnisse), Rollen, Prüfprotokoll-Einträge über `audit.ListBySubject` für Konto- und Mitglieds-ID (`at`, `action`, `target_type`, `actor_type`; `actor_id` nur, wenn es die Person selbst ist, sonst `"other"`; `details` werden weggelassen – könnten Kennungen anderer enthalten). Dazu Zwecke/Fristen des Kerns als feste Einträge im Format `vos-records.v1` aus `docs/datenschutz/{anmeldung,pruefprotokoll}.md` und `docs/mitglieder.md`.
- **ZIP-Aufbau** (Einträge nur aus festen Namen, Modul-IDs nach `manifest.ValidID` und Datei-`id` nach Vertragsmuster; `name` nie als Pfad – Zip-Slip ausgeschlossen):
  `bericht.html` (de), `report.html` (en), `manifest.json` (Erstellt, Status je Teil, SHA-256 je Eintrag), `core/person.json`, `core/records.json`, `modules/<id>/export.json` (Antwort unverändert), `modules/<id>/records.json`, `modules/<id>/files/<file-id>`.
- **Bericht:** eigenständiges HTML (`html/template`, Inline-CSS über `<style>`, kein JS, keine externen Quellen), gut druckbar: Verein, Datum, Person (Anzeigename), Übersicht je Teil mit Status, je Modul die Verarbeitungen (Zweck, Datenkategorien, Rechtsgrundlage, Frist, Empfänger aus `records`), Dateiliste (Anzeigename escapt → Pfad in der ZIP), Hinweis auf Art. 16–21 und Kontakt des Vereins. Texte aus einer Go-Übersetzungstabelle de/en im Paket.
- **HTTP-API** (in `server` verdrahtet): Selbst: `POST|GET|DELETE /api/v1/data-export`, `GET /api/v1/data-export/download`. Admin: dieselben unter `/api/v1/data-export/members/{id}`, Recht neu `core.privacy.manage` („Datenschutzanfragen bearbeiten“, in `CoreRights` und `AdminRights`, Katalogtext de/en). `POST` → `202` mit Status, `409` wenn schon ein Auftrag besteht. Download: `Content-Disposition: attachment; filename="auskunft-YYYY-MM-DD.zip"`, `Cache-Control: no-store`. Nur wer den Auftrag gestartet hat, sieht und lädt ihn.
- **Oberfläche (`web/app`):** Seite `/konto/meine-daten` (Link im Kontomenü neben Sicherheit) und Abschnitt „Datenauskunft“ in `member-edit` für Inhaber von `core.privacy.manage`. Doku: `docs/datenschutz/auskunft.md` (neu), Verweis in `docs/mitglieder.md`.

## Nicht im Umfang
- Kerndaten aus Postfach, Benachrichtigungen, Push, Kalender, Kacheln, Zähler, E-Mail-Protokoll (Teil b).
- Zustellung der Admin-Auskunft ins Postfach der Person, E-Mail „Auskunft bereit“, Datenübertragbarkeit (Art. 20) als maschinenlesbares Standardformat.
- Streaming großer Dateien in `modcall` (heute gepuffert, daher die 64-MiB-Grenze), CLI-Befehl.

## Akzeptanzkriterien
1. Tabellentest mit zwei Fake-Modulen (`httptest`, signierte Aufrufe über echten `modcall.Client`): ZIP enthält alle oben genannten Einträge, `export.json` byteweise gleich der Modulantwort, `manifest.json`-Prüfsummen stimmen.
2. Modul nicht erreichbar, antwortet `503`, verletzt den Vertrag (`vosconform` scheitert), `module` falsch, oder > 32 MiB: Auftrag wird `ready`, Bericht de und en nennt das Modul mit passendem Status; kein Modul fehlt im Bericht.
3. Datei mit `name` `../../etc/passwd` bzw. `a\b` und Hash-Abweichung: ZIP-Eintrag ist `modules/<id>/files/<file-id>`, kein Eintrag beginnt mit `/` oder enthält `..`; Hash-Abweichung → `files_incomplete`, Datei nicht in der ZIP.
4. Datei-`id` wird per `url.PathEscape` gesetzt und Subject per `QueryEscape`; Test prüft das rohe Request-Target am Fake-Modul.
5. Bericht escapt HTML in Modul-Texten (`<script>` in `purpose` erscheint als Text); keine externen URLs, kein `<script>` im Bericht.
6. Mitglied ohne Konto: kein Modulaufruf, Bericht enthält den Hinweis. Audit-Export enthält `actor_id` fremder Konten nur als `"other"` und keine `details`.
7. Rechte: ohne Sitzung `401`; Admin-Endpunkte ohne `core.privacy.manage` `403`; Konto B kann Auftrag von A weder sehen noch laden (`404`); zweiter `POST` während laufendem Auftrag `409`.
8. Ablauf: nach 24 h (Testuhr) bzw. nach `DELETE` ist die Datei weg und Download `404`; beim Start wird `<data_dir>/exports/` geleert. Höchstens 2 Aufträge laufen gleichzeitig.
9. Prüfprotokoll erhält `dataexport.requested`, `dataexport.completed` (nur Anzahl je Status), `dataexport.downloaded`, `dataexport.deleted`/`dataexport.expired` mit Ziel Konto/Mitglied; Test: kein Subject, Dateiname oder Inhalt in Protokoll und `slog`-Ausgabe.
10. Vitest: Seite zeigt Start, Fortschritt, Download mit Ablaufzeit, Löschen, Fehlerzustand; alle Texte über i18n (de + en). `./scripts/browsercheck` für `/konto/meine-daten` grün (360 px/Desktop, hell/dunkel, axe).

## Sicherheit & Datenschutz
- Die ZIP ist die heikelste Datei des Systems: kurze Haltedauer (24 h), 0600, nicht im Backup, nur für die auslösende Sitzung abrufbar; Admin-Auskunft braucht eigenes Recht `core.privacy.manage`, nicht `members.read`.
- Module sehen nur ihr pairwise Subject; der Kern gibt keinem Modul Daten anderer Module. Aufrufe nur über `modcall` mit Aufruf-Token; keine Weiterleitungen.
- Nie in Logs/Fehler/Audit: Subject, Request-Target mit Query, Dateinamen, Inhalte. Audit nur Aktion, Ziel-ID, Zählwerte.
- Löschfrist: Auftragsstatus nur im Speicher, ZIP 24 h; Audit-Einträge nach den Regeln des Prüfprotokolls. In `docs/datenschutz/auskunft.md` beschrieben.

## Bedienung
- `/konto/meine-daten`: kurze Erklärung, Knopf „Auskunft anfordern“; danach Fortschritt („2 von 5 Teilen“), dann „Herunterladen (bis <Zeit>)“ und „Jetzt löschen“; Hinweis bei Teilen mit Fehler. Kein Assistent nötig (ein Schritt), daher kein „Später“/„Jetzt nicht“.
- `member-edit`: Abschnitt „Datenauskunft“ mit demselben Bedienteil. Alle Texte in `web/app/src/locales` de + en; Material-3-Tokens, keine festen Farben; Status per Abfrage alle 2 s, solange `queued`/`running`.

## Vorbild
Mastodon-Archiv und Google Takeout: asynchron erzeugte ZIP, begrenzte Abholzeit, Ordner je Dienst. Übernommen: Ordner je Modul, Bericht als Einstieg, Ablauf nach kurzer Frist.

## Später
- Teil b: Kerndaten aus Postfach, Benachrichtigungen, Push, Kalender, Kacheln, Zähler, E-Mail-Protokoll; dann ist #23 erledigt. **Mit Teil a ist #23 nicht vollständig erledigt.**
- Admin-Auskunft ins Postfach der Person zustellen; Benachrichtigung „Auskunft bereit“; Grenze z. B. eine Auskunft je Woche und Person.
- Streaming-Aufruf in `modcall` für große Dateien; `vos dataexport` in der CLI.
