# Import-Assistent Teil c-i: vorhandene Mitglieder aktualisieren (#27)

## Ziel
Wer die Mitgliederliste exportiert, in Excel/LibreOffice korrigiert (Tippfehler im Namen, falsches Eintrittsdatum, neue Austritte) und wieder importiert, sieht heute nur „bereits vorhanden – übersprungen“ und muss jede Änderung einzeln von Hand nachtragen. Danach erkennt der Import vorhandene Mitglieder sicher an ihrer VereinOS-ID, zeigt jede Änderung je Feld in der Vorschau und übernimmt alle Änderungen und Neuanlagen zusammen oder keine.

## Umfang
- **Erkennung nur über die ID** (Annahme, siehe Offene Fragen): neues optionales Zielfeld `id` (Vorschlag über die Synonyme `id`, `mitgliedsid`, `memberid`; der Export schreibt die Spalte `id`). Eine Zeile mit ID, die im Register vorkommt, ist ein **Update**. Zeilen ohne ID bleiben wie bisher: neu oder über Name+Eintritt „bereits vorhanden“ (übersprungen, nie geändert). Name+Eintritt ändert nie ein Mitglied, weil eine falsche Zuordnung sonst unbemerkt fremde Daten überschreibt.
- **Unbekannte ID** (gelöscht oder aus anderer Installation): Die Zeile wird als neues Mitglied mit neuer ID angelegt, die ID der Datei wird nie übernommen. Die Vorschau zählt sie eigens (`unknown_id`) mit dem Hinweis, dass es auf Antrag gelöschte Personen sein können (Entscheidung 2026-11-09: keine Sperre, die Person entscheidet). Eine ID ist ungültig, wenn sie nicht die Form der Kern-IDs hat (`invalid_id`).
- **Überschreibbare Felder:** nur zugeordnete Felder. `given_name`, `family_name`, `joined_on` wie `members.Service.Update` (inkl. `after_left`). `left_on`: Mitglied ohne Austritt → Austritt eintragen (Semantik `Leave`, auch künftiges Datum). Mitglied mit künftigem Austritt → anderes Datum ersetzt ihn, leere Zelle ist Fehler `cancel_leave` (Zurücknehmen nur in der Mitgliederliste). Mitglied mit wirksamem Austritt (bis heute) → jeder abweichende Wert, auch leer, ist Fehler `already_left` (Austritt nicht korrigierbar, Rückkehr = Neueintritt). `retention_expired` gilt auch hier. `status` wird weiter nur gegen das sich ergebende `left_on` geprüft.
- **Neue Zeilenfehler:** `duplicate_in_file` auch für zweimal dieselbe ID. `duplicate_member`, wenn Name+Eintritt nach dem Update mit einem anderen Mitglied oder einer neuen Zeile zusammenfallen.
- **Vorschau** (`POST /members/preview`): zusätzlich `updated`, `unchanged`, `unknown_id` (Teil von `new`) und `changes` (höchstens 100 Einträge, `changes_truncated`): je Eintrag `line`, `field`, `old`, `new` (je höchstens 200 Zeichen). Der `digest` umfasst zusätzlich je erkanntem Mitglied ID und die aktuellen Werte der zugeordneten Felder im Register, damit ein zwischenzeitlich geändertes Register `409 digest_mismatch` ergibt.
- **Import** (`POST /members`): `members.Service.Import` bekommt Updates mit dazu (eigener Typ `ImportUpdate{ID, Changes, LeftOn}`) und arbeitet weiter in **einer Transaktion**: Neuanlagen, Updates (`member.update` mit `fields` und `source=import`), Austritte (`member.leave` mit `source=import`, bei Ersatz `replaced=true`), zuletzt `import.members`. Vor der Transaktion läuft für jedes Mitglied mit neuem oder geändertem Austritt der `leaveGuard` (Rechte `403 forbidden`, `409 last_admin`); der Trigger aus Migration 0036 fängt in der Transaktion ab, was dazwischen passiert, und rollt alles zurück. Nach dem Commit läuft `afterLeave` je Austritt (Konto sperren), Fehler nur geloggt wie bei `Leave`. Antwort `200 {"created", "updated", "skipped"}`.
- **Oberfläche** `web/app/src/pages/admin-import.tsx`, `lib/club-import.ts`: Feld „ID (aus VereinOS-Export)“ in der Zuordnung; Vorschau „120 Zeilen: 10 neu (davon 2 mit unbekannter ID), 25 geändert, 83 unverändert, 2 mit Fehlern“; Tabelle der Änderungen (Zeile, Feld, bisher → neu); Hinweis zu unbekannten IDs. Knopf „Importieren“ auch, wenn es nur Änderungen gibt. Im Bestätigungsdialog (frische Bestätigung wie bisher) stehen die Zahlen. Texte de + en über i18n.
- **CLI** `core/cmd/vos/import.go`: Zusammenfassung mit `updated`/`unchanged`/`unknown_id`, Änderungen nur als „line N: field1, field2“ ohne Werte; importiert auch, wenn es nur Änderungen gibt; Ausgabe „Imported: N created, U updated, M skipped“.
- **Migration:** nicht nötig (Spalte `id` existiert, kein neuer Schlüssel); 0037 bleibt frei.
- **Doku:** `docs/import.md` (Felder, Erkennung, Austritt, Vorschau, API, CLI, Prüfprotokoll, „Später“), `docs/datenschutz/import.md` (Datenarten, Datensparsamkeit: „Vorhandene Mitglieder werden nicht geändert“ ersetzen), `docs/datenschutz/pruefprotokoll.md` (neue Details).

## Nicht im Umfang
Erkennung über Name+Eintritt oder Mitgliedsnummer für Updates; Zurücknehmen eines Austritts; Löschen von Mitgliedern, die in der Datei fehlen; Blattauswahl, ODS; KI-Vorschlag in der CLI; weitere Datenarten.

## Akzeptanzkriterien
1. Export (CSV und XLSX) → Vornamen in einer Zeile ändern → Import: Vorschau `updated=1`, `unchanged=n-1`, `changes` mit `old`/`new`; nach Import hat das Mitglied den neuen Vornamen, Prüfprotokoll `member.update` (`fields=given_name`, `source=import`) und `import.members` mit `count_updated=1`.
2. Ein unveränderter Export importiert ohne Änderung: `updated=0`, kein `member.update`, `updated_at` unverändert.
3. Zeile ohne ID, deren Name+Eintritt im Register ist: weiter „bereits vorhanden“, nichts geändert.
4. Unbekannte ID: Vorschau zählt sie unter `new` und `unknown_id`; der Import legt sie mit **neuer** ID an. Ungültige ID → `invalid_id`.
5. Gleiche ID zweimal → `duplicate_in_file`; Update, das Name+Eintritt eines anderen Mitglieds ergibt → `duplicate_member`.
6. Austritt: leer→Datum trägt den Austritt ein (`member.leave`, Konto wird ab dem Datum gesperrt); künftig→anderes Datum ersetzt; künftig→leer `cancel_leave`; wirksamer Austritt mit abweichendem oder leerem Wert `already_left`. Tabellentests in `members` und `clubimport`.
7. Austritt des letzten wirksamen Admins per Import → `409 last_admin`, nichts geändert (kein Mitglied, kein Prüfprotokolleintrag). Austritt eines Kontos mit Rollen, die der Importierende nicht entziehen darf → `403 forbidden`, nichts geändert.
8. Register zwischen Vorschau und Import geändert (z. B. Name eines erkannten Mitglieds) → `409 digest_mismatch`.
9. Fehler in einer Zeile oder in der Transaktion → kein Mitglied angelegt oder geändert (Test mit erzwungenem Fehler nach dem ersten Update).
10. Logs enthalten nach Vorschau und Import keine Zellinhalte, Namen oder IDs (Test mit Log-Puffer); CLI-Ausgabe ohne Werte.
11. Oberfläche: vitest für Zusammenfassung, Änderungstabelle und Knopf bei „nur Änderungen“; `./scripts/browsercheck --core` ohne Befunde; `./scripts/check` grün.

## Sicherheit & Datenschutz
- Recht `core.members.write` und frische Bestätigung wie bisher; Austritte zusätzlich durch `leaveGuard` (keine Rechteausweitung über den Import, immer mindestens ein Admin).
- `old`/`new` gehen nur an den Browser des Importierenden (`no-store`), der die Daten ohnehin lesen darf; nie in Logs, Prüfprotokoll oder Assistenten-Stand. Prüfprotokoll nur Feldnamen und Zahlen.
- Keine neue Datenart, keine neue Frist: Die ID der Datei dient nur zum Abgleich im Speicher der Anfrage. Keine Sperrliste gelöschter Personen (Entscheidung 2026-11-09).
- Module sind nicht beteiligt; Konto-Sperre nur über die vorhandenen Kern-Hooks.

## Bedienung
Bestehender Assistent (Datei, Zuordnung, Vorschau mit „Später“/„Jetzt nicht“); neu nur das Feld `id`, die Änderungstabelle und Hinweise. Fehlertexte für `already_left` („Ein Austritt lässt sich nicht ändern; bei Rückkehr neu aufnehmen“), `cancel_leave`, `invalid_id`, `duplicate_member` über i18n.

## Vorbild
hitobito/OpenJVerein-Import: Abgleich über die eigene Personen-ID aus dem Export, Vorschau „neu/geändert/unverändert“ vor dem Übernehmen. Übernommen: nur die ID gleicht ab, Änderungsvorschau je Feld.

## Später
Blattauswahl und ODS; KI-Vorschlag in `vos import members`; weitere Datenarten (Rollen, Kontakte, Kalender); optional Abgleich über eine Vereins-Mitgliedsnummer (eigenes Feld, Migration).

## Offene Fragen
1. **Erkennungsschlüssel für Updates.** Empfehlung (so spezifiziert): nur die VereinOS-ID aus dem Export; Name+Eintritt nur fürs Überspringen wie bisher. Alternative Mitgliedsnummer bräuchte ein neues Feld im Register (Migration 0037) und ist eher ein eigener Job. Bitte bestätigen oder umentscheiden.
