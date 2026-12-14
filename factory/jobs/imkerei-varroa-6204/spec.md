# Imkerei W1: Varroa-Zählung mit Schadschwellen und Hinweis „Behandlung nötig“

## Ziel
Imkerinnen und Helfer können heute nur ankreuzen, dass Varroa „vorhanden“ ist (`varroa_present`); wie stark ein Volk befallen ist und ob behandelt werden muss, steht nirgends. Danach erfassen sie natürlichen Milbenfall, Puderzucker- und Auswaschprobe auch offline am Volk, sehen den Verlauf als Kurve und bekommen je Volk den Hinweis „Behandlung nötig“, wenn die Schadschwelle des Monats überschritten ist.

## Umfang
- **Migration `0019_varroa.sql`** (SQLite, STRICT): Tabelle `varroa_counts` (`id` UUID vom Client, `apiary_id`, `hive_id` NOT NULL, `method` ∈ `NATURAL_FALL|SUGAR_ROLL|ALCOHOL_WASH`, `date` = Zähltag, `board_inserted_at` nur bei Milbenfall, `mites` 0–100000, `bee_grams` 1–500 nur bei Proben, `note` ≤ 1000, `created_by_sub`, `created_at`, `updated_at`; Index `(hive_id, date)`). Tabelle `varroa_thresholds` (`owner_sub`, `month` 1–12, `fall_per_day` REAL NULL, `per_10g` REAL NULL, PK `(owner_sub, month)`) plus `varroa_threshold_reviews` (`owner_sub` PK, `confirmed_at`).
- **Kennzahlen** (eine Funktion in Go und TypeScript, gleiche Testfälle): Milbenfall je Tag = `mites / Tage` (Tage = `date − board_inserted_at`, 1–30, ganze Tage); Probe = Milben je 10 g = `mites × 10 / bee_grams`; Prozent = Milben je 10 g (Annahme 10 g ≈ 100 Bienen, als Text an der Zahl).
- **Vorgaben** fest im Code (`store/varroa_defaults.go`, mit Quellenangabe je Wert als Kommentar): Milbenfall/Tag Mai 3, Juni 5, Juli 10, Aug 10, Sep 5, Okt 3, Nov 1, Dez 1, Jan–Apr leer (nach dem Varroa-Konzept Aumeier/Liebig/Boecking, wie im Varroa-Plan von Stockkarte); Proben je 10 g Jun–Sep 3, sonst leer. Leer = keine Bewertung. Eigene Werte überschreiben je Monat; bis zur Bestätigung zeigt die Oberfläche „Vorgabe – bitte prüfen“. Schwellen gelten je Besitzer des Standes, auch für Helfer an geteilten Ständen.
- **Bewertung `store.VarroaStatus(ctx, actor, now) ([]VarroaHiveStatus, error)`** – die feste Quelle für W3 (Erinnerungen). Je aktivem Volk, das der Akteur sehen darf: letzte Zählung der letzten 45 Tage; `treatment_needed`, wenn ihr Wert die Schwelle des Monats ihres Zähltags (Methode passend) **übersteigt** und danach keine Aktion `TREATMENT` am Volk liegt. Felder: `hiveId`, `apiaryId`, `countId`, `date`, `method`, `value`, `threshold`, `treatmentNeeded`. Keine Seiteneffekte, keine Benachrichtigungen.
- **Endpunkte** (`api/varroa.go`): `GET /api/varroa-counts?hiveId=&startDate=&endDate=` (Leserecht, Rolle ≥ VIEWER), `POST /api/varroa-counts` (idempotent über Client-`id` wie `quick-checks`; `RightWrite` als OWNER oder `RightWrite`/`RightHelp` als EDITOR), `DELETE /api/varroa-counts/{id}` (nur online; OWNER oder eigener Eintrag), `GET /api/varroa/status?apiaryId=` (liefert `VarroaStatus`), `GET`/`PUT /api/varroa/thresholds` (nur eigene, `RightWrite`; PUT setzt `confirmed_at`), `POST /api/varroa/thresholds/reset`.
- **Offline:** neue Warteschlangen-Art `varroaCount.create` in `web/imkerei/src/lib/queue.ts`/`save.ts`, Beschriftung mit Volk/Stand wie `quickCheck.create`; offline erfasste Zählungen erscheinen in Liste und Kurve als „nicht gesendet“. Eigene Erfassung statt Feld in der Durchsicht, weil der Milbenfall über Tage läuft und ohne Durchsicht abgelesen wird.
- **Oberfläche** (`web/imkerei`): Abschnitt „Varroa“ auf der Volksseite mit Knopf „Zählung erfassen“ (Dialog `components/varroa-count.tsx`: Methode als Segmente, Felder je Methode, Ergebnis sofort mit Schwelle), Liste der Zählungen, Kurve über `components/line-chart.tsx` (zwei Reihen: Milben/Tag, Milben je 10 g; Schwelle als Text in Tabelle/Beschreibung). Hinweis „Behandlung nötig“ als Abzeichen am Volk (Volksliste, Stand) und in „Hinweise“ der Übersicht sowie auf „Heute“ (`helper-home.tsx`). Seite „Varroa-Schwellen“ (Einstellungen neben Behandlungsmitteln) mit 12 Monatszeilen. In der Schnellkontrolle neben `varroa_present` ein Link „Milben zählen“ auf den Dialog.
- `/vos/export` (Zählungen im Volk, eigene Schwellen, eigene Zählungen an fremden Ständen wie `authoredQuickCheckJSON`), `/vos/erase` (Zählungen mit den Völkern; an fremden Ständen `created_by_sub` lösen: `varroa_counts` in `authoredTables`), `/vos/records` (Zweck „Bestandsgesundheit/Varroa-Überwachung“, Frist wie Durchsichten). MCP-Zusammenfassung unverändert.
- `modules/imkerei/module.json` Version `2026.11.18`; Eintrag `imkerei` aus `packaging/module-images.json` entfernen. Texte de+en, übrige Sprachen fallen zurück. README des Moduls und Hilfe (`docs/hilfe/de|en`) um Varroa ergänzen.

## Nicht im Umfang
Behandlungsempfehlung (Mittel, Dosis), Benachrichtigungen/Erinnerungen (W3), Auswertung über alle Völker eines Vereins, Bearbeiten einer Zählung (löschen und neu erfassen), Fotos der Windel, KI-Zählung, Brutbefall/Drohnenbrut-Untersuchung, Schwellen je Stand oder je Ableger/Wirtschaftsvolk.

## Akzeptanzkriterien
1. Migration 0019 läuft auf einer Datenbank mit Stand 0018 und erneut ohne Fehler; Go-Test prüft CHECK-Grenzen (Tage 1–30, `bee_grams` nur bei Proben, `board_inserted_at` nur bei Milbenfall).
2. Tabellentest Kennzahlen (Go und vitest, gleiche Fälle): 21 Milben in 3 Tagen → 7,0/Tag; 6 Milben in 50 g → 1,2 je 10 g.
3. Tabellentest `VarroaStatus`: Juli-Zählung 12/Tag ohne Behandlung → `treatmentNeeded`; danach `TREATMENT` → nicht mehr; 10/Tag (gleich Schwelle) → nicht; April (leer) → nicht; Zählung älter als 45 Tage → nicht; eigene Schwelle 8 → 9/Tag löst aus; Helfer sieht nur Völker freigegebener Stände.
4. API-Tests: EDITOR mit `RightHelp` legt an, VIEWER bekommt 403, fremder Stand 404; zweites POST mit gleicher `id` liefert denselben Eintrag ohne Dublette; Helfer darf nur eigene Zählung löschen.
5. vitest: offline erfasste Zählung landet als `varroaCount.create` in der Warteschlange, wird nach Netzrückkehr gesendet und erscheint danach genau einmal.
6. vitest: Volksseite zeigt Kurve und Liste; Abzeichen „Behandlung nötig“ erscheint an Volk, Stand, Übersicht und „Heute“, wenn der Status es meldet.
7. Schwellen-Seite zeigt Vorgaben mit „Vorgabe – bitte prüfen“, Speichern blendet den Hinweis aus, „Auf Vorgaben zurücksetzen“ stellt sie wieder her.
8. `sdk/vosconform` bleibt grün; Export enthält Zählungen und Schwellen; nach Erase sind Zählungen des Subjekts weg bzw. an fremden Ständen entkoppelt.
9. `./scripts/check` grün (i18ncheck, keine festen Farben); `./scripts/browsercheck` für Volksseite mit Dialog und Schwellen-Seite: 360 px/Desktop, hell/dunkel, axe ohne Befund.

## Sicherheit & Datenschutz
Zählungen sind Bestandsdaten; personenbezogen nur über `created_by_sub` (Anzeige des Namens wie bei Schnellkontrollen). Rechte serverseitig über `requireRole`; Schwellen nur vom Besitzer änderbar. Keine Milbenzahlen oder Namen in Logs. Löschfrist wie Durchsichten; Zählungen gehen mit dem Volk endgültig. Keine Daten an Kern oder andere Module außer über `/vos/*`.

## Bedienung
Dialog statt Assistent (eine Eingabe); der Hinweis „bitte prüfen“ auf der Schwellen-Seite hat „Später“ (bleibt auf der Übersicht als Hinweis) und „Jetzt nicht“ (verschwindet, Seite im Menü weiter erreichbar). Zahlenfelder mit `inputMode="numeric"`, Methode und Tage vorbelegt (Milbenfall, Windel vor 3 Tagen). Alle Texte über i18n, Material-3-Tokens, 360 px.

## Vorbild
Stockkarte: Varroa-Plan (Schadschwellen nach natürlichem Milbenfall, 3-tägige Gemülldiagnose) für Vorgaben und Texte; Schnellkontrolle/Warteschlange von Stockkarte bzw. Imkerei 2g für Idempotenz und Offline-Weg.

## Später
Erfassung in der Runde am Stand und Sammeldurchsicht; Bearbeiten offline; Schwellen je Volkstyp (Ableger strenger); Zähler-Erinnerung „Windel ziehen“ (W3); Vereinsauswertung/Varroa-Monitoring-Meldung; Brutuntersuchung.
