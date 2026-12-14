# Export-Assistent Teil c-ii (#28): Völkerliste der Imkerei und Modularten im Assistenten

## Ziel
Seit c-i kann der Kern Moduldaten exportieren, aber kein Modul liefert welche, und der Assistent unter `/verwaltung/export` kennt nur die vier Kern-Arten aus einer festen Liste. Danach liefert die Imkerei die Völkerliste (`imkerei.hives`), und der Assistent zeigt alle Arten, die `/kinds` dem Konto anbietet, mit Namen und Spalten aus dem Manifest und einem Hinweis bei personenbezogenen Spalten.

## Umfang
- **Imkerei-Manifest** `modules/imkerei/module.json`: `provides.exports` mit einer Art `hives`, Name „Völkerliste“/„Hive list“, Recht `imkerei.staende.lesen`, Spalten `apiary` (Stand/Apiary), `name` (Volk/Colony), `status` (Status), `installation_date` (Einweiselung/Installation date), `notes` (Notizen/Notes, `personal: true`); vorausgewählt `apiary`, `name`, `status`. Version auf `2026.11.0`.
- **Imkerei-Endpunkt** `GET /vos/club-export/{kind}` in `modules/imkerei/internal/api` (neben `/vos/export` hinter `s.Calls.Wrap`, `vosMethod(GET)`), Abfrage in `internal/store` (neue Funktion, z. B. `HiveExportPage`):
  - Actor = `store.Actor{Sub: subject, Shares: <Verzeichnis frisch>}` wie `server.actor` – also genau die Völker, die das Konto in der Oberfläche sieht (eigene Stände + geteilte per `accessCTE`, alle Rollen).
  - Annahme: ARCHIVED-Völker fehlen (wie die Standardliste der Oberfläche); alle anderen Status sind enthalten.
  - Reihenfolge `a.name, a.id, h.name, h.id`; Keyset-Cursor (opak, base64url, passt zu `^[A-Za-z0-9_.~-]{1,256}$`), 500 Zeilen je Seite; `total` = Anzahl aller passenden Zeilen.
  - Zellen: `apiary` = Name des Stands, `status` = Code (`ACTIVE`, `SOLD` …, sprachneutral), `installation_date` = `YYYY-MM-DD` oder `null`, `notes` = Text (leer ⇒ `""`), nur die verlangten Spalten in deren Reihenfolge.
  - Fehler nach Vertrag `vos-club-export.v1`: unbekannte/doppelte Spalte, fehlendes `subject`, kaputter Cursor ⇒ 400 `invalid`; unbekannte Art ⇒ 404; Subject ohne Daten ⇒ `total` 0.
- **Test** `modules/imkerei/internal/api/vos_test.go`: `conformtest.ClubExport` mit Anna (sieht ≥ 1 Volk, auch ein geteiltes), `UnknownSubject`, `Raw`; dazu tabellengetriebene Tests für Zugriff und Paging.
- **Oberfläche** `web/app/src/lib/club-export.ts`, `pages/admin-export.tsx`, Locales de+en:
  - Arten kommen aus `GET /api/v1/club-export/kinds` statt aus `KINDS`/`allowedKinds` (Server filtert nach Rechten); `Kind` wird zu `string`. Kern-Arten behalten ihre i18n-Texte; Modularten nutzen `name`/`column_names` in der Sprache der Oberfläche, Rückfall en→de, sonst der Schlüssel.
  - Formate und Statusfilter aus `/kinds` (`formats`, `status`) – Modularten zeigen also nur XLSX/CSV/JSON, keinen Statusfilter.
  - Spalten aus `personal` bekommen einen sichtbaren Zusatz „personenbezogen“; ist mindestens eine davon gewählt, erscheint ein Hinweis (z. B. „Notizen können Angaben zu Personen enthalten. Nur exportieren, wenn du sie brauchst.“).
  - Gespeicherter Stand mit Modulart wird wiederhergestellt, wenn die Art in `/kinds` steht; sonst neuer Stand mit der ersten Art. Fehler beim Laden von `/kinds` ⇒ vorhandene Fehleranzeige mit „Erneut versuchen“.
  - Download wie bisher (Check, frische Bestätigung, Download-URL `…/imkerei.hives?…`); 502 `module_unavailable` bekommt einen eigenen Text („Das Modul ist gerade nicht erreichbar …“).
- **Browsercheck** `web/e2e/flows/core/export.spec.ts`: Im `--core`-Lauf ist die Imkerei bereits als Route ohne Container registriert (Upstream `127.0.0.1:9`), ihr Manifest ist also im Kern und `imkerei.hives` steht in `/kinds`. Annahme: das Erstkonto hat alle Rechte; falls nicht, gibt `flows/core/setup.ts` ihm eine Rolle mit `imkerei.staende.lesen`. Der Ablauf prüft: Völkerliste wählbar, Vorauswahl, Zusatz an `notes`, Hinweis nach Ankreuzen, nur drei Formate; dann „Später“, Seite neu öffnen ⇒ Völkerliste mit gewählten Spalten wieder da, dann „Jetzt nicht“ (keine Karte bleibt für andere Abläufe). Kein Download im Browser (Modul läuft nicht; die echten Daten decken Go-Tests ab).
- **Doku**: `docs/export.md` (Völkerliste, wer was sieht, ARCHIVED fehlt), `modules/imkerei/README.md`, `docs/browserpruefung.md` (Ablauf export).

## Nicht im Umfang
Bestandsbuch als zweite Art; Filter je Modulart; übersetzte Statuswerte; vereinsweiter Export aller Stände mit Admin-Recht; Assistent für Konten **nur** mit Modulrecht (siehe Später; der Assistent bleibt hinter `EXPORT_RIGHTS`/`WizardRights`, die CLI `vos export imkerei.hives` geht auch ohne Kern-Recht); Circuit-Breaker für `/vos/*`; Kern-Migration.

## Akzeptanzkriterien
1. `vos module validate modules/imkerei/module.json` grün; `./scripts/check` grün.
2. `conformtest.ClubExport` läuft im Imkerei-Test ohne Fehler (alle Spalten, umgekehrte Reihenfolge, eine Spalte, unbekanntes Subject, ohne Token abgewiesen).
3. Store-Test: Konto sieht eigene + geteilte Stände; bei veraltetem Verzeichnis nur eigene; fremde Stände und ARCHIVED-Völker nie; 1 201 Völker ergeben drei Seiten ohne Lücke/Doppel in stabiler Reihenfolge, `total` = 1 201.
4. Nur verlangte Spalten werden gelesen und geliefert; `notes` erscheint nur, wenn verlangt. Kaputter Cursor ⇒ 400 `invalid`.
5. Kern-Integration (bestehender Test mit echtem Imkerei-Handler oder c-i-Testmodul): `GET /api/v1/club-export/imkerei.hives?format=csv&columns=apiary,name` liefert die Zeilen des Kontos.
6. vitest: Arten kommen aus `/kinds`; Modulart zeigt Namen/Spalten in de und en (Rückfall en→de); `personal`-Zusatz und Hinweis nur bei gewählter personenbezogener Spalte; nur XLSX/CSV/JSON; gespeicherter Stand mit `imkerei.hives` wird wiederhergestellt, mit verschwundener Art verworfen; 502 `module_unavailable` zeigt den eigenen Text.
7. `./scripts/browsercheck --core --flow core/export` grün (360 px/Desktop, hell/dunkel, axe, CSP) mit dem neuen Abschnitt Völkerliste.
8. `pnpm` i18ncheck: alle neuen Texte in de und en.

## Sicherheit & Datenschutz
- Recht `imkerei.staende.lesen` und frische Bestätigung prüft der Kern (c-i); das Modul begrenzt per `subject` und `accessCTE` auf das Sichtbare, Shares nur bei frischem Verzeichnis (fail closed wie die Oberfläche).
- `notes` kann Personenbezug haben: nicht vorausgewählt, in Manifest `personal`, Hinweis in der Oberfläche. Keine neue Speicherung, keine neue Löschfrist; `/vos/records` unverändert (Daten bleiben die von `hives`).
- Subject, Cursor und Zellwerte nie in Logs (gilt auch für den Request-Log der Imkerei: Query von `/vos/*` wird schon nicht geloggt – beibehalten).
- Modulgrenzen: Imkerei nutzt nur `sdk/`; der Kern kennt keine Imkerei-Tabellen; die Oberfläche kennt keine Imkerei-Spalten fest.

## Bedienung
Assistent bleibt dreistufig mit „Später“ und „Jetzt nicht“; Modularten erscheinen als weitere Optionen nach den Kern-Arten, mit Modulname als Untertitel. Alle festen Texte über i18n (de + en), Material-3-Tokens, 360 px ohne horizontales Scrollen.

## Vorbild
Home Assistant (UI aus deklarierten Fähigkeiten), YunoHost (gleicher Konformitätslauf je Modul).

## Später
- Assistent für Konten nur mit Modulrecht: `WizardRights` und `EXPORT_RIGHTS`/Verwaltungsnavigation um Rechte der Modularten aus `/kinds` erweitern.
- Bestandsbuch (Behandlungen) als zweite Imkerei-Art; Statusfilter und übersetzte Statuswerte für Modularten.
- Browsercheck `--core` mit laufendem Imkerei-Container und echtem Download.
- Circuit-Breaker für Kern-Aufrufe `/vos/*`, Fehler von `SetWriteDeadline` loggen, Admin-Recht für vereinsweite Modulexporte.
