# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Web-Teil übersprungen, Oberfläche nicht geändert)

## Befunde
1. [niedrig] modules/beitraege/internal/store/auditreport.go (AuditReportSince) – Gemeldete Abweichung zu `since`: Ohne `since` gilt ab dem jüngsten Lauf exklusiv (`>`), mit `since` inklusive (`≥`). Bewertung: vertretbar. Die Spec verlangt „ab dem jüngsten Lauf" und „nicht davor". Ein Eintrag mit exakt der Zeit des Laufs gehört praktisch immer zu dessen Vorbereitung, also wäre inklusiv das Falsche. Das Risiko, eine Änderung in derselben Millisekunde nach dem Lauf zu verlieren, ist vernachlässigbar. Die Abweichung ist im Code-Kommentar und in build.md dokumentiert. → Beibehalten. Optional im README einen Satz ergänzen, dass die Grenze ohne `since` exklusiv ist. Das im Bericht ausgegebene `since` (Laufzeit) liefert bei Wiedereingabe inklusiv ein Element mehr.
2. [niedrig] store/prenotice.go (`prenoticeWarnings`, `PrenoticeListFor`, `writePrenotice`) – Je Mandat laufen 2 bis 4 Einzelabfragen (Ankündigungen, Audit, `iban_head`, Duplikatsuche). Bei lokalem SQLite und Vereinsgrößen unkritisch. → Bei Bedarf später gebündelt abfragen (ein Join je Lauf).
3. [niedrig] api/prenotices.go – `auditReportCSV` benennt die Datei mit `s.Store.Today()` (Tagesdatum), nicht mit `since`. Das passt zur Spec, die dafür nichts vorgibt. Kein Handlungsbedarf.

Geprüft ohne Beanstandung: Stufenlogik (je Ankündigung höchste erreichte Stufe ist gleichbedeutend mit der Filterkaskade der Spec); IBAN-Zeitpunkt aus `audit` vor `iban_changed_at`; FORM-Toleranz über den ersten Bankarbeitstag; Ersetzen am selben Tag in derselben Transaktion, in der Zeitzone des Vereins; Rollback bei Renderfehler; `CreateCollection` unverändert, `prenotice_warnings` rein additiv und immer eine Liste; Rechte (Liste `einziehen`, Kassenprüfung `lesen`); 400 bei leerem oder doppeltem Parameter; Logs nur mit `rows`; Bericht ohne IBAN und Namen; Tests decken die Akzeptanzkriterien 1 bis 11 ab; README, Verarbeitungsverzeichnis und `records.go` sind aktualisiert.

Urteil: OK
