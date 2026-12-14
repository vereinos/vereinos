# Kern: Prüfprotokoll für Admin-Aktionen (Paket + Speicher)

## Ziel
Vorstand und Datenschutzbeauftragte eines Vereins müssen nachvollziehen können, wer wann welche Verwaltungsaktion ausgelöst hat (Rechenschaftspflicht DSGVO Art. 5 Abs. 2, Sicherheit Art. 32). Danach gibt es im Kern ein Paket, in das spätere Funktionen (Mitglieder, Rollen, Exporte, Terminal) Einträge nur anhängen können, die nach einer festen Frist automatisch und nachweisbar verschwinden.

## Umfang
- **Migration** `core/internal/store/migrations/0003_audit_log.sql` (0002 gehört dem Mitglieder-Job). Tabelle `audit_log` (STRICT):
  `seq INTEGER PRIMARY KEY AUTOINCREMENT` (Nummern nie wiederverwendet, auch nach Bereinigung), `at TEXT NOT NULL` (UTC, `time.RFC3339`, sekundengenau → lexikalisch sortierbar), `actor_type TEXT NOT NULL CHECK (actor_type IN ('user','module','system'))`, `actor_id TEXT NOT NULL`, `action TEXT NOT NULL`, `target_type TEXT NOT NULL DEFAULT ''`, `target_id TEXT NOT NULL DEFAULT ''`, `details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details))`. Indizes auf `(actor_id)`, `(target_type, target_id)`, `(at)`.
- **Trigger** (Absicherung „nur anhängen“ gegen Programmierfehler und versehentliches SQL):
  - `BEFORE UPDATE ON audit_log` → immer `RAISE(ABORT, 'audit_log is append-only')`.
  - `BEFORE DELETE ON audit_log WHEN OLD.at > strftime('%Y-%m-%dT%H:%M:%SZ','now','-90 days')` → `RAISE(ABORT, …)`. Löschen ist damit nur für Einträge älter als die Mindestfrist möglich; genau das braucht die Bereinigung, sonst nichts.
- **Paket** `core/internal/audit` (nur Standardbibliothek + `store`):
  - `New(s *store.Store, opts Options) (*Log, error)`; `Options{Retention time.Duration}`; Standard `DefaultRetention = 365*24h`, erlaubt `MinRetention = 90*24h` bis `MaxRetention = 3*365*24h`, sonst Fehler. Uhr als nicht exportiertes Feld (für Tests ersetzbar).
  - `Entry{Actor Actor; Action string; Target Target; Details map[string]string}`, `Actor{Type, ID string}`, `Target{Type, ID string}`; `Record` = `Entry` + `Seq int64` + `At time.Time`.
  - `Append(ctx, Entry) (int64, error)` und `AppendTx(ctx, tx *sql.Tx, Entry) (int64, error)` – Letzteres, damit Aufrufer die Änderung und ihren Eintrag in **einer** Transaktion schreiben (kein Eintrag ohne Änderung, keine Änderung ohne Eintrag). `at` setzt immer das Paket, nie der Aufrufer.
  - Prüfung vor dem Schreiben (`ErrInvalidEntry`, mit `%w`): Akteurtyp aus der festen Menge, `ActorID` nicht leer (≤ 64 Zeichen); `Action` passt auf `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$` (z. B. `member.create`), ≤ 64 Zeichen; Ziel entweder ganz leer oder Typ + ID gesetzt (je ≤ 64); Details ≤ 16 Schlüssel, Schlüssel `^[a-z][a-z0-9_]{0,31}$`, Werte ≤ 128 Zeichen, gesamt ≤ 1 KiB JSON.
  - `List(ctx, Filter) ([]Record, error)`; `Filter{ActorID, TargetType, TargetID, Action string; Since, Until time.Time; BeforeSeq int64; Limit int}` – neueste zuerst, Blättern über `BeforeSeq`, `Limit` Standard 100, höchstens 1000. Alle Werte als SQL-Parameter.
  - `ListBySubject(ctx, id string, limit int)` – Einträge, in denen `id` Akteur **oder** Ziel ist (Grundlage für Auskunft Art. 15).
  - `Purge(ctx) (int64, error)` – löscht alle Einträge mit `at < jetzt − Retention` in einer Transaktion, hängt danach selbst `audit.purge` (Akteur `system`/`audit`, Detail `count`) an, schreibt die Anzahl per `slog` (ohne IDs) und beendet mit `PRAGMA wal_checkpoint(TRUNCATE)` (siehe `store/doc.go`).
- **Paketdoku** `core/internal/audit/doc.go` (Englisch): Regel „nur IDs, keine Klartext-Personendaten in Details – Feldnamen ja, Feldwerte nein“, Zweck, Frist, Verhalten bei Löschung.
- **Verarbeitungsverzeichnis-Eintrag** `docs/datenschutz/pruefprotokoll.md` (Deutsch, ≤ 30 Zeilen): Zweck, Datenarten, Rechtsgrundlage, Frist, Empfänger, Verhalten bei Auskunft/Löschung.
- **Tests** `core/internal/audit/audit_test.go` (tabellengetrieben, `storetest.New`).
- **Annahme:** Personen- und Modul-IDs sind opake, nicht wiederverwendete Kennungen (TEXT). Keine Fremdschlüssel auf Mitglieder – das Protokoll muss Löschungen überdauern und darf vom Mitglieder-Schema nicht abhängen.

## Nicht im Umfang
HTTP-Endpunkte, CLI-Befehl, Oberfläche; Verdrahtung in `main.go`/`server.go` und regelmäßiger Aufruf von `Purge`; Frist in `config`; Einträge aus Mitglieder-/Rollen-Code; IP-Adressen, User-Agent, Korrelations-IDs; Hash-Kette.

## Akzeptanzkriterien
1. `./scripts/check` ist grün; `store.Open` auf frischer Datei ergibt `SchemaVersion` = 3 (nach Merge des Mitglieder-Jobs mit 0002).
2. `Append` liefert steigende `seq`; `List` ohne Filter gibt sie neueste zuerst zurück, `At` ist UTC und stammt aus der Paket-Uhr.
3. Ungültige Einträge (je ein Tabellenfall: falscher Akteurtyp, leere Akteur-ID, Aktion `Member.Create`, Ziel nur mit Typ, 17 Detail-Schlüssel, Wert mit 129 Zeichen, Details > 1 KiB) liefern `errors.Is(err, ErrInvalidEntry)` und schreiben nichts.
4. `UPDATE audit_log SET action='x'` direkt per SQL schlägt fehl; `DELETE` eines Eintrags mit `at` = jetzt − 10 Tage schlägt fehl; mit `at` = jetzt − 100 Tage gelingt es.
5. `AppendTx` in einer Transaktion, die zurückgerollt wird, hinterlässt keinen Eintrag.
6. Filter `ActorID`, `TargetType`+`TargetID`, `Action`, `Since`/`Until`, `BeforeSeq` und `Limit` (inkl. Kappung bei 1000) liefern jeweils genau die erwarteten Einträge.
7. `ListBySubject("m1")` findet Einträge mit `m1` als Akteur und als Ziel, keine anderen.
8. `Purge` mit Retention 90 Tage entfernt Einträge älter als 90 Tage, behält jüngere, gibt die Anzahl zurück und hinterlässt einen `audit.purge`-Eintrag; ein zweiter Aufruf gibt 0 zurück. `New` mit Retention 30 Tage oder 4 Jahre liefert einen Fehler.
9. `seq` nach `Purge` ist größer als jede vorher vergebene Nummer (AUTOINCREMENT).

## Sicherheit & Datenschutz
- **Personenbezug:** Akteur- und Ziel-ID sind personenbezogen (pseudonym). Gespeichert werden nur IDs, Aktionsname und knappe Details (Feldnamen, Zähler, IDs) – nie Namen, E-Mail, Adressen, IBAN oder alte/neue Feldwerte. Technisch erzwungen sind Form und Größe der Details; der Inhalt bleibt Regel (Doku + Review).
- **Zweck/Rechtsgrundlage:** Nachweis der Verantwortlichkeit und Erkennung von Missbrauch (Art. 5 Abs. 2, Art. 32; Art. 6 Abs. 1 lit. c/f). Die DSK-Orientierungshilfe „Protokollierung“ verlangt eine vorab festgelegte, am Auswertungszyklus orientierte Frist und Löschung danach.
- **Frist:** Standard 365 Tage – Auswertungszyklus im Verein ist das Geschäftsjahr (Kassenprüfung, Entlastung des Vorstands). Untergrenze 90 Tage (Missbrauch muss nach Bemerken noch prüfbar sein), Obergrenze 3 Jahre (regelmäßige Verjährung, § 195 BGB).
- **Löschung eines Mitglieds (Art. 17):** Protokolleinträge bleiben bis Fristende stehen (Art. 17 Abs. 3 lit. b/e: Nachweispflicht, Rechtsansprüche). Da der Kern nach der Löschung keine Zuordnung ID → Person mehr hat und Details keine Klartextdaten enthalten, sind die Restdaten praktisch anonym. Die Löschung selbst wird protokolliert (Nachweis der Erfüllung). **Auskunft (Art. 15):** über `ListBySubject`.
- **„Nur anhängen“ – Abwägung:** Trigger schützen gegen Fehler im Kern und versehentliches SQL, nicht gegen jemanden mit Schreibzugriff auf die Datei (der kann Trigger entfernen). Eine Hash-Kette ohne externen Anker würde ein solcher Angreifer einfach neu berechnen; mit fristgebundener Löschung braucht sie zudem Checkpoints. Nutzen gering, Aufwand mittel → bewusst später, mit Anker (siehe Später). Die Datei ist 0600, Zugriff nur über den Kern.
- **Modulgrenzen:** Paket ist `internal`; Module schreiben später nur über die Kern-API, nie direkt.

## Bedienung
Keine Oberfläche in diesem Job.

## Vorbild
hitobito protokolliert Änderungen über `paper_trail` (Versions-Tabelle mit `whodunnit`, Objekttyp/-ID); wir übernehmen das Muster Akteur + Aktion + Zieltyp/-ID, aber **ohne** gespeicherte Feldwerte (Datensparsamkeit).

## Später
- Verdrahtung in `vos-core` (täglicher `Purge`, Frist in `config`) zusammen mit dem Mitglieder-Store.
- Einträge aus Mitglieder, Rollen/Rechte, Exporte, Modul-Lebenszyklus, Web-Terminal-Sitzungen.
- API-Endpunkt + CLI `vos audit list` (nur Admins), Oberfläche mit Filter.
- Manipulationserkennung: HMAC-Hash-Kette mit Anker außerhalb der Datenbank (Supervisor/Backup), Prüfbefehl `vos audit verify`.
- Einbindung in die DSGVO-Werkzeuge (Auskunft, Verarbeitungsverzeichnis).
