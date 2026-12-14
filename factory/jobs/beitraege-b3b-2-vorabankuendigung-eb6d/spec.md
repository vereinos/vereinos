# Beiträge B3b-2: Vorabankündigungs-Liste, Prüfung im Einzugslauf, Kassenprüfungsliste

## Ziel
Die Kassenwartin muss jedem Kontoinhaber vor dem Einzug Betrag und Termin ankündigen (SEPA-Vorabankündigung), weiß heute aber nicht, ob die gedruckten Mandatsformulare noch passen. Danach erzeugt sie zum geplanten Ausführungsdatum eine Liste je Mandat als Druck und CSV für den Serienbrief, die Laufvorschau warnt je Mandat ohne passende Ankündigung, und Kassenprüfer sehen, welche Mandate und Gläubigerdaten seit dem letzten Lauf angelegt oder geändert wurden (Konzept Abschnitt 5, Abläufe 4, 5, 9; E5, E10).

## Umfang
Nur Backend in `modules/beitraege` (Store, Routen, `internal/printout`, Tests, README, Verarbeitungsverzeichnis in `internal/api/records.go`). Keine Modul-Migration nötig (`prenotices` mit `source=LIST` besteht seit 0004); falls doch nötig, dann `0009`. Keine Kern-Migration.
- **Liste** `POST /api/prenotices/list` `{collection_date?, format: "html"|"csv", lang}` (Recht `beitraege.einziehen`, Schlüssel nicht nötig). Auswahl wie die Laufvorschau (`selectCharges` zum Datum, ohne Datum der früheste Tag): je Mandat eine Zeile mit Mandatsreferenz, Kontoinhaber (`holder_name`), IBAN maskiert (`DE89 •••• 1234` bzw. `••••1234`), Betrag (Summe aller Posten des Mandats), Ausführungsdatum, Gläubigername, Gläubiger-ID. Ohne Gläubiger-ID `409` wie beim Formular. In **einer** Transaktion: je Zeile ein `prenotices`-Eintrag (`LIST`, `due_on` = Ausführungsdatum), dann Ausgabe; scheitert sie, bleibt nichts. Druckseite über `printout` (de/en, `html/template`, vorhandenes `print.css`, Golden Files); CSV mit BOM, `;` (de) bzw. `,` (en), CRLF, jedes Textfeld gegen Formeln geschützt wie `csvText` in `modules/imkerei/internal/ui/medicinerecord.go` (führendes `= + - @ Tab CR` → `'`), Beträge als Zahl mit Dezimalzeichen der Sprache, Dateiname `vorabankuendigung-<datum>.csv` bzw. `prenotice-<date>.csv`.
- **Je Tag jüngste Zeile** (Backlog B2b): Schreibt `LIST` oder `FORM` eine Ankündigung, ersetzt sie in derselben Transaktion eine vorhandene mit gleichem Mandat, `source`, `due_on` und gleichem Erstelltag (Datum von `created_at` in der Zeitzone des Vereins). Mehrfachdruck an einem Tag hinterlässt so je Mandat und Termin genau eine Zeile; ältere Tage bleiben als Nachweis.
- **Prüfung im Lauf:** `GET /api/collections/preview` bekommt das optionale Feld `prenotice_warnings` (immer eine Liste, leer wenn alles passt): je Mandat ein Eintrag `{mandate_id, mandate_reference, reason}`. Regel je Mandat der Vorschau, `D` = Ausführungsdatum, `A` = Betrag des Mandats, erste zutreffende Stufe gewinnt:
  1. keine Ankündigung des Mandats → `missing`;
  2. keine mit passendem Termin (Regel unten) → `date`;
  3. keine mit Termin und Betrag `A` → `amount`;
  4. alle passenden vor der letzten IBAN-Änderung erzeugt → `iban_changed`. Zeitpunkt: jüngster `audit`-Eintrag `MANDATE_CHANGED` mit IBAN-Detail des Mandats, sonst `iban_changed_at` – nicht `iban_changed_at` allein, das Buchen (B3a-2) setzt es auf `NULL`;
  5. keine passende mit Erstelltag ≤ `D − prenotice_days` Kalendertage → `too_late`.
  Termin passt bei `due_on = D`, bei `FORM` auch, wenn `D` der erste TARGET2-Bankarbeitstag ab `due_on` ist (Fälligkeitsplan „fällig am 1.3.“, Einzug am nächsten Bankarbeitstag). Warnungen blockieren `POST /api/collections` nicht und ändern weder Datei noch `file_sha256`. Gemeinsame Schnittstelle mit B3b-1 (rein additiv, keine Umbenennung): B3b-1 fügt `recollect` und bei `POST` `recollect_item_ids` hinzu; dieser Job nur `prenotice_warnings`.
- **Kassenprüfung** `GET /api/audit-report?since=` und `…/audit-report/csv?since=&lang=` (Recht `beitraege.lesen`). `since` (ISO-Zeit) fehlt → `created_at` des jüngsten Laufs, der nicht `DISCARDED`/`REJECTED` ist; ohne solchen Lauf alles in der Aufbewahrungszeit des `audit`. Inhalt: `since`, Einträge `MANDATE_CHANGED` (at, sub, mandate_id, Referenz – bei gelöschtem Mandat `null`, detail wie gespeichert) und `CREDITOR_CHANGED` (at, sub, detail), sortiert nach Zeit; dazu Zählung „angelegt“/„geändert“. Ohne IBAN, ohne Kontoinhaber-Namen. CSV mit demselben Formelschutz.

## Nicht im Umfang
Oberfläche (B5-iii); Versand per E-Mail und `source=MAIL` (B7); Anschriften im Serienbrief (liegen im Kern, nicht im Modul); Druckseite der Kassenprüfung (CSV genügt vorerst); Rücklastschrift und Wiedereinzug (B3b-1); Auflösung von `sub` in Namen.

## Akzeptanzkriterien
1. `POST /api/prenotices/list` mit `format=html` liefert die Druckseite (Golden File de und en) mit Referenz, Kontoinhaber, maskierter IBAN, Betrag, Datum, Gläubiger-ID; keine volle IBAN im Ergebnis (Test sucht die IBAN der Testdaten).
2. Dieselbe Route mit `format=csv` liefert BOM, Trennzeichen je Sprache und schützt einen Kontoinhaber `=HYPERLINK(...)` mit führendem `'` (Tabellentest für `= + - @`).
3. Je Mandat der Liste entsteht genau ein `prenotices`-Eintrag `LIST` mit Betrag und `due_on` = Ausführungsdatum; scheitert die Ausgabe (Test-Renderer gibt Fehler), ist keine Zeile geschrieben.
4. Zweimal Liste bzw. zweimal Mandatsformular am selben Tag ergibt je Mandat und Termin eine Zeile mit der jüngsten `created_at`; am Folgetag erneut gedruckt ergibt zwei Zeilen.
5. Ohne Recht `beitraege.einziehen` `403` für die Liste; ohne Gläubiger-ID `409`; ungültiges Datum, Format oder Sprache `400`.
6. Vorschau-Tabellentest für jede Stufe: `missing`, `date`, `amount`, `iban_changed` (Ankündigung vor der IBAN-Änderung, auch nachdem ein Lauf mit SMNDA gebucht ist), `too_late` (Erstelltag `D − prenotice_days + 1`), und kein Eintrag bei passender `LIST`-Ankündigung genau `prenotice_days` vor `D`.
7. `FORM`-Ankündigung mit `due_on` an einem Samstag passt zu `D` = folgender Montag (bzw. Dienstag nach Ostermontag), nicht zu einem späteren Tag.
8. Mit Warnungen legt `POST /api/collections` den Lauf an; `file_sha256` gleicht dem Lauf ohne Ankündigungsdaten; die übrigen Felder der Vorschau sind unverändert (vorhandene Tests bleiben grün).
9. `GET /api/audit-report` ohne `since` beginnt beim jüngsten nicht verworfenen/abgelehnten Lauf und zeigt Anlegen, IBAN-Änderung, Widerruf eines Mandats und eine Gläubiger-Änderung danach, aber nicht davor; mit `since` ab diesem Zeitpunkt; ohne Lauf alles.
10. Bericht und CSV enthalten weder IBAN noch Kontoinhaber-Namen (Test); ohne `beitraege.lesen` `403`.
11. Logs der neuen Routen enthalten nur Methode, Muster, Status, Dauer und Anzahl Zeilen (kein Name, keine Referenz).
12. README (Abschnitt „Was es kann“, Rechte) und Verarbeitungsverzeichnis (`prenotices`: Zweck um Liste ergänzt, Quelle `LIST`, Frist wie Mandat) sind aktualisiert; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Liste nur mit `beitraege.einziehen` (schreibt Nachweise, zeigt Namen), Kassenprüfung mit `beitraege.lesen` (Konzept Abschnitt 6). IBAN nur maskiert, kein `IBAN_SHOWN` nötig. `prenotices` folgt der Löschfrist des Mandats (`ON DELETE CASCADE`, Export/Erase über vorhandene Wege); das Ersetzen am selben Tag ist die einzige Löschung außerhalb der Frist. Kassenprüfung liest nur `audit` (2 Jahre, ohne IBAN/Namen) und Mandatsreferenzen. Keine personenbezogenen Daten in Logs. Modulgrenze: nur Moduldatenbank, kein Kern-Paket.

## Prüfpunkt R2 (Mensch, vor dem Merge)
- **Frist:** `prenotice_days` Kalendertage (Standard 14, 1–60) zwischen Erstelltag der Ankündigung und Ausführungsdatum; Verkürzung nur, wenn Satzung/Beitragsordnung oder Mandat es vorsieht – die Einstellung prüft das nicht.
- **Form:** Liste als Druck/CSV für Serienbrief; Nachweis ist die `prenotices`-Zeile („Liste erzeugt am“), nicht der Versand. Inhalt: Betrag, Ausführungsdatum, Mandatsreferenz, Gläubiger-ID, Gläubigername.
- **Wirksamkeit des Fälligkeitsplans:** `FORM` gilt nur bei gleichem Betrag und Termin (Fälligkeit oder erster Bankarbeitstag danach) und nur, wenn nach der letzten IBAN-Änderung erzeugt; Satz-, Ermäßigungs- oder IBAN-Änderung erzwingt so eine neue Ankündigung. Zu prüfen: reicht die Bankarbeitstag-Toleranz, und ist „je Tag jüngste Zeile“ als Nachweis ausreichend?

## Vorbild
OpenJVerein (Vorabankündigung als Serienbrief/Liste aus dem Abrechnungslauf); CSV-Formelschutz aus Modul Imkerei (Jahresbericht, Arzneimittelbuch).

## Später
Druckseite der Kassenprüfung; Anschriften für den Serienbrief über die Kern-API; E-Mail-Versand (B7); Oberfläche (B5-iii).
