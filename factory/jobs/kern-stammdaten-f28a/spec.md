# Kern K4 (Teil 1): Mitglieder-Stammdaten – Felder, Vereinsauswahl, Rechte, Auskunft

## Ziel
Ein echter Verein braucht mehr als Name und Eintritt: Kontakt für Einladungen und Rundmail (K5), Anschrift, Geburtsdatum für Jugend und Ehrungen, eine Mitgliedsnummer. Heute muss er das außerhalb von VereinOS führen. Danach kann die Administration genau die Felder einschalten, die ihr Verein braucht; jedes Feld ist optional, hat Zweck und Löschfrist im Verzeichnis und steht in der Auskunft. Was aus ist, wird weder gezeigt noch gespeichert.

## Umfang
- **Migration `0045_member_details.sql`:** neue, nullable Spalten in `members`: `member_number`, `email`, `phone`, `street`, `postal_code`, `city`, `country`, `birth_date` (je mit Kommentar Zweck/Frist, CHECKs wie bei 0002). Eindeutiger Index auf `member_number` (`COLLATE NOCASE`, nur wo nicht NULL). Einzeilige Tabelle `member_field_config` (`fields` = sortierte, kommagetrennte Liste eingeschalteter Felder, Standard leer; `wizard` `open|later|dismissed|done`; `updated_at`). Bestehende Installationen: alle Felder aus, keine Änderung sichtbar außer dem Hinweis (Bedienung).
- **Felder und Regeln** (`core/internal/members`): `member_number` 1–20 Zeichen aus Buchstaben, Ziffern, `-./`; `email` ≤ 254 Zeichen, genau ein `@`, keine Leer-/Steuerzeichen, Domain klein gespeichert; `phone` ≤ 30 Zeichen aus Ziffern, Leerzeichen, `+-/()`; `street`, `city` wie Namen (≤ 100); `postal_code` ≤ 10 aus Buchstaben, Ziffern, Leerzeichen, `-`; `country` ISO 3166-1 alpha-2 (groß); `birth_date` `JJJJ-MM-TT`, nicht in der Zukunft, nicht nach `joined_on` (`after_joined`). Leerer String oder `null` im PATCH löscht den Wert. Fehlercodes wie bisher feldweise (`invalid`, `too_long`, `invalid_chars`, `invalid_date`, `taken` für doppelte Nummer, `disabled` für ausgeschaltetes Feld). Fehlermeldungen wiederholen nie die Eingabe.
- **API:** `GET/POST/PATCH /api/v1/members…` nehmen die neuen Felder an und geben **nur eingeschaltete** zurück (eingeschaltet, aber leer: `null`). `GET /api/v1/members/next-number` (Recht write): Vorschlag = größte rein numerische Nummer + 1, sonst `1`; die Oberfläche trägt ihn bei „Neues Mitglied“ vor, er bleibt änderbar. `GET /api/v1/members/fields` (read; liefert eingeschaltete Felder, damit Formulare sie kennen), `PUT /api/v1/members/fields` `{"fields": [...]}` und `GET/PUT …/fields/wizard` (Recht `core.club.write`).
- **Ausschalten löscht:** Ein Feld ausschalten leert in derselben Transaktion die Spalte bei allen Mitgliedern (SQLite `secure_delete` wie beim Löschen). Braucht frische Bestätigung (`403 reauth_required`); die Antwort vorher (`PUT` mit `"dry_run": true`) nennt die Anzahl betroffener Mitglieder.
- **Recht Geburtsdatum:** neues Recht `core.members.birthdate` in `access` (Admin hat es automatisch). Ohne es fehlt `birth_date` in jeder Antwort (auch Liste, Export der Liste), Schreiben → `403 forbidden` mit `rights`. Begründung: Name + Anschrift + Geburtsdatum ist der klassische Datensatz für Identitätsmissbrauch, und das Alter verrät mehr als nötig; Übungsleitung oder Kasse brauchen Kontaktdaten, aber kein Geburtsdatum. Kontakt- und Anschriftsfelder gehen mit `core.members.read`.
- **Prüfprotokoll:** `member.update`/`member.create` nennen weiter nur Feldnamen; neu `member.fields_set` (Ziel `club/member_fields`, Details `enabled`, `disabled`, `erased=<anzahl>`), nie Werte.
- **Verzeichnis (`ropa`):** je Feld bzw. Feldgruppe (Mitgliedsnummer, E-Mail, Telefon, Anschrift, Geburtsdatum) eine Datenart mit Zweck, Rechtsgrundlage (Art. 6 Abs. 1 lit. b), Empfängern und Frist („wie Mitglied; beim Ausschalten sofort“); nur eingeschaltete Felder erscheinen. Golden-Dateien aktualisieren.
- **Auskunft (`dataexport`):** die eingeschalteten, gesetzten Felder stehen in JSON und Bericht (de/en).
- **Oberfläche (`web/app`):** Mitglied anlegen/bearbeiten/Detail zeigen nur eingeschaltete Felder (Geburtsdatum nur mit Recht); Land als Auswahl; Einstellungsseite „Angaben zu Mitgliedern“ unter Verwaltung → Verein mit Schalter, Zweck und Frist je Feld; Bestätigungsdialog beim Ausschalten mit Anzahl. i18n de + en (übrige Sprachen per Fallback), Hilfe de/en, `./scripts/browsercheck --core`.
- **Doku:** `docs/mitglieder.md` (Felder, Regeln, API, Recht), `docs/rollen.md` (neues Recht), `docs/datenschutz/` (Verweis auf neue Datenarten).

## Nicht im Umfang
- Import/Export-Spalten (clubimport/clubexport), Spaltenwahl und Suche/Filter in der Mitgliederliste – Teil 2.
- Selbst bearbeiten unter „Meine Daten“; Weitergabe an Module (Mitgliederverzeichnis bleibt bei `sub` + Anzeigename).
- IBAN/Bankdaten (Beitragsmodul K6), E-Mail-Versand (K5), Geltungsbereich-Filter (Vereinsstruktur Teil 4, 0046).

## Akzeptanzkriterien
1. Migration 0045 läuft auf einer Datenbank mit Mitgliedern aus Release 2026.11.11; danach sind alle Felder aus und `GET /api/v1/members/{id}` liefert dieselben Felder wie vorher (Test).
2. Tabellengetriebene Tests decken jede Feldregel aus „Umfang“ inkl. Fehlercode ab; die Datenbank-CHECKs lehnen ungültige Werte auch ohne Service ab.
3. PATCH mit einem ausgeschalteten Feld → `400 invalid` mit `fields.<feld>=disabled`; Antworten enthalten ausgeschaltete Felder nicht (Test).
4. Eine zweite Nummer `17` neben `17` oder `a-1` neben `A-1` → `400` mit `taken`; `next-number` liefert bei Nummern `3`, `10`, `A-1` den Vorschlag `11`, ohne Nummern `1` (Test).
5. Ausschalten eines Felds ohne frische Bestätigung → `403 reauth_required`; mit Bestätigung sind die Werte aller Mitglieder `NULL`, `dry_run` nennt vorher die richtige Anzahl, genau ein `member.fields_set` mit `erased` steht im Prüfprotokoll (Test).
6. Ohne `core.members.birthdate` fehlt `birth_date` in Einzel- und Listenantwort; PATCH/POST mit `birth_date` → `403` mit `rights` (Test); Admin sieht und schreibt es.
7. Prüfprotokoll und Logs enthalten bei Anlage/Änderung nur Feldnamen, nie Werte (Test sucht E-Mail/Telefon im Audit und im slog-Puffer).
8. Verarbeitungsverzeichnis zeigt genau die eingeschalteten Datenarten mit Zweck und Frist (Golden-Tests de/en).
9. Die Auskunft (ZIP: JSON und Bericht) enthält gesetzte Felder; Löschen nach Frist und auf Antrag entfernt sie mit dem Mitglied (bestehende Tests erweitert).
10. Oberfläche: Formulare zeigen nur eingeschaltete Felder, „Neues Mitglied“ trägt den Nummernvorschlag vor; Einstellungsseite schaltet Felder, Ausschalten zeigt Anzahl und verlangt Bestätigung (vitest).
11. Hinweis-Karte auf der Mitgliederliste mit „Einrichten“, „Später“, „Jetzt nicht“; Zustand bleibt nach Neuladen (vitest).
12. `./scripts/check` grün; `./scripts/browsercheck --core` ohne Befund auf Mitglied bearbeiten und Einstellungsseite (360 px/Desktop, hell/dunkel, axe).

## Sicherheit & Datenschutz
- Privacy by Default: alle Felder aus; nur die Administration (`core.club.write`) schaltet ein, Ausschalten löscht sofort und braucht frische Bestätigung.
- Lesen der Kontakt-/Anschriftsfelder nur mit `core.members.read`, Geburtsdatum zusätzlich `core.members.birthdate`, Schreiben mit `core.members.write` (+ Geburtsdatum-Recht).
- Frist aller neuen Felder = Frist des Mitglieds (`member_retention_years`), Backups 14 Tage; keine Werte in Logs oder Prüfprotokoll.
- Module bekommen keines der Felder; `memberdir` bleibt unverändert (Test bleibt grün). Keine neue Abhängigkeit.

## Bedienung
- Hinweis-Karte auf der Mitgliederliste (nur mit `core.club.write`, solange `wizard` = `open`/`later`): „Welche Angaben braucht euer Verein?“ – „Einrichten“ (zur Einstellungsseite), „Später“ (wieder nach nächster Anmeldung), „Jetzt nicht“ (`dismissed`).
- Einstellungsseite: je Feld Schalter mit einem Satz Zweck und Frist; kein Feld vorausgewählt. Alle Texte über i18n (de + en).

## Vorbild
OpenJVerein: Stammdaten-Umfang (Mitgliedsnummer fortlaufend, Anschrift, Geburtsdatum), Bankdaten bewusst getrennt im Beitragsbereich. hitobito: Sichtbarkeit sensibler Personenangaben an eigene Berechtigung gebunden.

## Später
- Teil 2: Spalten in clubimport (Zuordnung, Vorschau, Abgleich über Mitgliedsnummer) und clubexport (CSV/XLSX, Geburtsdatum nur mit Recht); Mitgliederliste mit Spaltenwahl, Suche (Name, Nummer, E-Mail) und Filter (Ort, Jahrgang).
- Selbstpflege unter „Meine Daten“ (Art. 16); abgeleitete Angaben ohne Geburtsdatum (Altersgruppe, Jubiläum) für Jugend/Ehrungen.
- Vertrag für Module (z. B. E-Mail für K5) mit eigener Berechtigung.
