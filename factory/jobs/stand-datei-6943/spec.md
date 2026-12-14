# Stand-Datei: Versionen und Konfiguration einer Installation lesen und vergleichen

## Ziel
Wer Test und Produktion betreibt, sieht heute nicht auf einen Blick, worin sich die beiden Installationen unterscheiden (Kern-Version, Module, Einstellungen, Rollen). Danach erzeugt jede Installation einen deterministischen „Stand“ als JSON ohne Geheimnisse und personenbezogene Daten, und `vos stand diff` zeigt den Unterschied zweier Stände lesbar an. Das Format ist die Grundlage für Transport (#19) und Updates (#20).

## Umfang
- **Paket `core/internal/stand`** (nur Standardbibliothek, importiert keine anderen Kern-Pakete, damit auch `vos` es nutzen darf):
  - Typ `Stand` mit Format `"format": "vereinos-stand/1"` und den Feldern
    `core` (`version`, `schema` = Nummer der letzten Migration), `config` (Objekt Schlüssel → Wert),
    `modules` (Liste `{id, version, digest}`; `null`, wenn kein Supervisor angebunden ist),
    `roles` (Liste `{id, name, builtin, rights[]}`).
  - `Encode(Stand) []byte`: Listen nach `id` sortiert, `rights` sortiert, Objektschlüssel sortiert, 2 Leerzeichen Einrückung, abschließender Zeilenumbruch. Kein Zeitstempel, kein Hostname: gleicher Zustand ergibt byte-gleiche Datei.
  - `Decode([]byte) (Stand, error)`: lehnt unbekanntes `format`, unbekannte Felder und Dateien > 1 MiB ab.
  - `Diff(a, b Stand) []Change`: flache, sortierte Pfade (`core.version`, `config.public_url`, `modules.imkerei.version`, `roles.kasse.rights`); bei `rights` die hinzugekommenen/weggefallenen Rechte einzeln.
- **Aufbau im Kern** (`core/cmd/vos-core/stand_wiring.go`, analog `modules_wiring.go`): sammelt `version.Version`, `store.SchemaVersion`, die effektive Konfiguration, Module vom Supervisor-Client, Rollen aus `roles.Service.ListRoles`.
  - Konfiguration über eine **explizite Liste** erlaubter Schlüssel (heute alle aus `config.Keys()`, keiner ist geheim). Neue Schlüssel müssen dort bewusst als „aufnehmen“ oder „weglassen“ eingetragen werden (Test, siehe AK 6).
  - Der Supervisor-Client (`core/internal/modules/client.go`) übernimmt zusätzlich das Feld `digest`, das `vos-supervisor serve` schon liefert.
- **API** `GET /api/v1/stand` mit Recht `core.system.read` (bestehend), Antwort `application/json` = `Encode`. Supervisor konfiguriert, aber nicht erreichbar: `503` (nie ein unvollständiger Stand). Kein Supervisor konfiguriert: `modules: null`.
- **CLI `vos`** (`core/cmd/vos/stand.go`, Hilfe in `usage`):
  - `vos stand show [--out <datei>]` – holt den Stand über die API (Anmeldung wie bei `members`); `--out` überschreibt nie, wie bei `export`.
  - `vos stand diff <a.json> <b.json>` – offline, ohne Anmeldung. Ausgabe je Zeile: `~ pfad: alt -> neu`, `- pfad: wert` (nur in a), `+ pfad: wert` (nur in b); Kopfzeile mit beiden Dateinamen. Exit wie `diff(1)`: 0 gleich, 1 Unterschiede, 2 falscher Aufruf oder ungültige Datei. Aufruf z. B. `vos stand diff test.json prod.json`.
- **Doku**: neue `docs/stand.md` (Format, Beispiel, Ablauf Test/Prod vergleichen), Einträge in `docs/cli.md` (inkl. Hinweis, dass `vos` jetzt auch `stand` aus dem Kern nutzt).
- **Keine Migration** nötig.

## Nicht im Umfang
- Einspielen eines Stands, Transport, Freigabe, Rollback (#19); Updates/Signaturprüfung (#20).
- Benannte Instanzen (`vos stand diff test prod` mit hinterlegten URLs/Sitzungen je Instanz).
- Oberfläche in der Verwaltung.
- Weitere Einstellungen aus der Datenbank (Verein, KI-Anbieter, externe Anmeldung, OIDC-Clients, Ingress).
- Rollen-Zuweisungen (personenbezogen) – bleiben dauerhaft draußen.

## Akzeptanzkriterien
1. `stand.Encode` ist deterministisch: Tabellentest mit unsortierter Eingabe (Module, Rollen, Rechte) ergibt sortierte, byte-gleiche Ausgabe; zweimaliges Encode→Decode→Encode ist identisch.
2. `stand.Decode` lehnt unbekanntes `format`, unbekannte Felder und > 1 MiB mit Fehler ab (Tabellentest).
3. `stand.Diff` erkennt: geänderte Kern-Version, geänderten Konfigurationswert, Modul nur in a / nur in b / andere Version / anderer Digest, Rolle nur in einer Seite, hinzugekommenes und weggefallenes Recht; gleiche Stände ergeben keine Änderung (Tabellentest).
4. `GET /api/v1/stand`: ohne Anmeldung 401, ohne `core.system.read` 403, mit Recht 200 und gültiges `vereinos-stand/1`; Supervisor konfiguriert und nicht erreichbar → 503; ohne Supervisor `modules: null` (Handler-Tests mit Fake-Supervisor).
5. Die Antwort enthält keine Werte aus Geheimnis-Quellen: Test, der einen Kern mit gesetzten Sitzungs-/OIDC-Schlüsseln, KI-API-Schlüssel und Mitgliedern aufbaut und prüft, dass weder Schlüssel noch Mitglieds- oder Kontodaten noch Rollen-Zuweisungen in der Ausgabe vorkommen.
6. Test schlägt fehl, wenn `config.Keys()` einen Schlüssel enthält, der in der Stand-Liste weder als aufgenommen noch als ausgelassen eingetragen ist.
7. `vos stand diff` gibt 0/1/2 wie beschrieben zurück; Ausgabe für ein Beispielpaar entspricht einer Golden-Datei in `core/cmd/vos/testdata/`.
8. `vos stand show --out x.json` legt die Datei neu an und verweigert, wenn sie existiert; ohne `--out` nach stdout.
9. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Lesen nur mit `core.system.read`; die API ändert nichts.
- Stand enthält nur Versionen, Digests, Konfigurationswerte aus der Positivliste und Rollen-Definitionen. Keine Schlüssel, Token, Passwörter, Zugangsdaten der Module, keine Mitglieder, Konten oder Zuweisungen – also keine personenbezogenen Daten, keine Löschfrist nötig.
- Kein Logging des Inhalts; `vos stand diff` liest nur lokale Dateien.
- Modulgrenzen: Moduldaten werden nicht abgefragt, nur der Supervisor-Zustand, den der Kern schon kennt.

## Vorbild
Stockkarte `ops/transport` (deklarativer Stand als Datei, Vergleich vor dem Transport); Home Assistant: Versionen von Core und Add-ons als Systeminfo. Übernommen: eine Datei, maschinen- und menschenlesbar, Grundlage für späteres Einspielen.

## Später
- Benannte Instanzen und `vos stand diff test prod` direkt gegen zwei Kerne.
- Ansicht und Download in *Verwaltung → System*, Diff grafisch.
- Weitere Einstellungen (Verein ohne Kontaktdaten, KI-Anbieter ohne Schlüssel, externe Anmeldung ohne Secret, Ingress, OIDC-Clients ohne Secret).
- `vos-supervisor stand` für den Host-Teil (Supervisor-Version, Katalog) und Stand als Eingabe für Transport (#19) und Updates mit signierten Images (#20).
