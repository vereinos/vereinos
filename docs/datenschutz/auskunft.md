# Auskunft (Art. 15 DSGVO)

Wer im Verein ein Konto hat, fordert unter *Konto → Meine Daten* (`/konto/meine-daten`) eine Auskunft über alle Daten an, die Kern und Module über ihn speichern. Für ein Mitglied (auch ohne Konto) tut das die Administration im Abschnitt *Datenauskunft* der Mitgliedsseite, mit dem eigenen Recht `core.privacy.manage` („Datenschutzanfragen bearbeiten“, siehe [Rollen](../rollen.md)); `core.members.read` genügt nicht. Ergebnis ist eine ZIP-Datei mit einem lesbaren Bericht auf Deutsch und Englisch und den Daten selbst.

> **Teil a.** Diese Auskunft enthält Mitgliedschaft, Konto, Rollen, Prüfprotokoll und alle Module. Postfach, Benachrichtigungen, Push-Geräte, Kalender, Kacheln, Zähler und das E-Mail-Protokoll des Kerns kommen mit Teil b dazu; bis dahin gibt die Administration sie auf Antrag gesondert heraus (siehe die jeweiligen Verzeichnisse unter `docs/datenschutz/`).

## Ablauf

1. **Anfordern:** `POST` legt einen Auftrag an (`queued`). Je Person (Konto, sonst Mitglied) gibt es höchstens einen laufenden oder abholbereiten Auftrag; ein zweiter ergibt `409 exists`, auch wenn ihn jemand anderes angefordert hat. Höchstens zwei Aufträge laufen gleichzeitig, weitere warten.
2. **Sammeln** (`running`, Fortschritt `done`/`total`: ein Schritt für den Kern, einer je Modul):
   - **Kern:** Mitglied (alle Spalten), Konto (Anzeigename, angelegt, gesperrt und warum, Mitglied gelöscht, Passkeys mit Name, Anlage und letzter Nutzung ohne Schlüssel, ob eine Authenticator-App eingerichtet ist, verknüpfte externe Anbieter ohne die Kennung beim Anbieter), Rollen und alle Einträge des [Prüfprotokolls](pruefprotokoll.md), in denen Konto- oder Mitglieds-ID Auslöser oder Ziel ist (seitenweise, vollständig). Aus dem Prüfprotokoll kommen nur `at`, `action`, `target_type`, `actor_type` und `actor_id`; `actor_id` steht nur da, wenn die Person selbst ausgelöst hat, sonst `"other"`. Ziel-IDs und Details fehlen, weil sie Kennungen anderer Personen enthalten können.
   - **Module:** jedes installierte Modul der Modulverwaltung, auch gestoppte (die erscheinen als „nicht erreichbar“). Der Kern ruft über `modcall` mit Aufruf-Token (siehe [Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md)) `GET /vos/records` (höchstens 1 MiB) und `GET /vos/export?subject=…` (höchstens 32 MiB) auf, mit dem paarweisen `sub`, den das Modul bei der Anmeldung sieht; das Subject ist als Query-Wert escapt. Beide Antworten prüft `sdk/vosconform`, `module` muss die Modul-ID sein. Jede Datei aus `files` holt der Kern mit `GET /vos/export/files/<id>?subject=…` (`id` als Pfadsegment escapt) und nimmt sie nur auf, wenn Größe und SHA-256 stimmen. Grenzen: 64 MiB je Datei, 256 MiB Dateien je Modul, 1 GiB je ZIP. Kein Modul sieht Daten eines anderen.
   - **Mitglied ohne Konto:** Module werden nicht gefragt (sie kennen die Person nicht); der Bericht sagt das.
3. **Abholen** (`ready`): 24 Stunden ab Fertigstellung (`expires_at`), beliebig oft, nur von der Person, die den Auftrag gestartet hat. Danach, nach *Jetzt löschen* (`DELETE`) und bei jedem Start des Kerns ist die Datei weg. Ein fehlgeschlagener Auftrag (`failed`, etwa wenn die Kern-Datenbank nicht antwortet) lässt sich neu anfordern.

Der Stand je Modul steht in der Oberfläche, im Bericht und in `manifest.json`:

| Status | Bedeutung |
| --- | --- |
| `ok` | vollständig |
| `unreachable` | nicht erreichbar (Netz, Zeitlimit, gestoppt, keine Adresse) |
| `error` | das Modul meldet einen Fehler nach `vos-error.v1`, etwa `unavailable`; der Code steht dabei |
| `invalid` | Antwort verletzt den Vertrag oder nennt ein anderes Modul |
| `too_large` | Export oder Dateien über den Grenzen; was passte, ist enthalten |
| `files_incomplete` | mindestens eine Datei fehlt (Größe oder Prüfsumme stimmte nicht) |

Liefert ein Modul kein gültiges Verarbeitungsverzeichnis, nimmt der Kern die Daten trotzdem auf, und der Bericht sagt „Zwecke/Fristen nicht verfügbar“. Kein Modul wird still weggelassen.

## Inhalt der ZIP-Datei

| Eintrag | Inhalt |
| --- | --- |
| `bericht.html`, `report.html` | Bericht auf Deutsch und Englisch: Verein, Datum, Anzeigename, Übersicht je Teil mit Status, je Teil die Verarbeitungen (Zweck, Datenarten, Rechtsgrundlage, Frist, Empfänger), Dateiliste (Anzeigename → Eintrag in der ZIP), Hinweis auf die Rechte nach Art. 16–21 und Kontakt des Vereins (Absenderadresse des Vereinspostfachs, falls eingerichtet). Eigenständiges HTML ohne Skript und ohne externe Quellen, gut druckbar; alle Texte der Module sind escapt. |
| `manifest.json` | Erstellungszeit, Status je Teil, Größe und SHA-256 jedes anderen Eintrags |
| `core/person.json` | Kerndaten (siehe oben) |
| `core/records.json` | Verarbeitungen des Kerns im Format `vos-records.v1` (Mitglieder, Konten, externe Anbieter, Prüfprotokoll) |
| `modules/<id>/export.json` | Antwort des Moduls, byteweise unverändert |
| `modules/<id>/records.json` | Verarbeitungsverzeichnis des Moduls |
| `modules/<id>/files/<datei-id>` | Dateien des Moduls |

Einträge entstehen nur aus festen Namen, Modul-IDs nach dem Muster des Manifests und Datei-IDs nach dem Muster des Vertrags. Der Dateiname, den die Person vergeben hat (`name`), erscheint nur escapt im Bericht und wird nie zum Pfad: Kein Eintrag beginnt mit `/` oder enthält `..`.

## API

| Aufruf | Antwort |
| --- | --- |
| `POST /api/v1/data-export` | `202` mit Status, `409 exists`, wenn schon ein Auftrag besteht |
| `GET /api/v1/data-export` | `200` mit Status, `404 not_found` ohne eigenen Auftrag |
| `DELETE /api/v1/data-export` | `204`, `404 not_found` |
| `GET /api/v1/data-export/download` | die ZIP-Datei mit `Content-Disposition: attachment; filename="auskunft-JJJJ-MM-TT.zip"`, `404 not_found`, wenn nichts abholbereit ist |
| dieselben unter `/api/v1/data-export/members/{id}` | für das Mitglied `{id}`, Recht `core.privacy.manage` (`403 forbidden`); unbekanntes Mitglied `404 not_found` |

Status: `{"status": "queued|running|ready|failed", "done", "total", "created_at", "finished_at", "expires_at", "no_account", "parts": [{"part": "core|module", "module", "status", "error"}]}`. `parts` ist erst bei `ready` gefüllt. Ohne Sitzung `401 unauthenticated`. Jede Antwort hat `Cache-Control: no-store`. Einen fremden Auftrag sieht niemand: Er ist für alle außer der auslösenden Person `404`. Die Oberfläche fragt alle 2 Sekunden nach, solange der Auftrag `queued` oder `running` ist.

## Datenschutz

**Zweck:** Erfüllung des Auskunftsrechts der Person (Art. 15 DSGVO), Rechtsgrundlage Art. 6 Abs. 1 lit. c DSGVO.

**Speicherung und Frist:** Der Auftragsstand liegt nur im Arbeitsspeicher des Kerns und endet mit dem Neustart. Die ZIP-Datei liegt 24 Stunden in `<data_dir>/exports/` (Ordner `0700`, Datei `0600`) und ist die heikelste Datei des Systems. Der Kern löscht sie nach Ablauf (Prüfung stündlich und bei jedem Abruf), nach `DELETE` und beim Start; dabei entfernt er alles in `exports/`, was zu keinem laufenden oder abholbereiten Auftrag gehört. Das Backup nimmt den Ordner nicht mit (es sichert nur `core.db`, `core.key` und die PDFs des Postfachs, siehe [Backup](../backup.md)).

**Wer sieht was:** Nur die Sitzung des Kontos, das den Auftrag gestartet hat, sieht Stand und Datei. Gibt die Administration eine Auskunft für ein Mitglied heraus, lädt sie die Datei herunter und übergibt sie auf sicherem Weg; eine Zustellung ins Postfach folgt später. Module sehen nur ihr eigenes paarweises Subject.

**Prüfprotokoll:** `dataexport.requested` (Auslöser: anfordernde Person), `dataexport.completed` (Auslöser `system/dataexport`, Details `result` = `ready` oder `failed` und je Status die Anzahl der Teile, etwa `ok=3`, `unreachable=1`), `dataexport.downloaded` (vor der Auslieferung geschrieben), `dataexport.deleted` (Auslöser: anfordernde Person) und `dataexport.expired` (Auslöser `system/dataexport`). Ziel ist `principal/<konto-id>`, für ein Mitglied ohne Konto `member/<mitglieds-id>`. Die Einträge folgen der Frist des [Prüfprotokolls](pruefprotokoll.md).

**Nie** in Logs, Fehlermeldungen oder im Prüfprotokoll: das Subject, das Request-Target mit Query, Dateinamen und Inhalte. Logs nennen höchstens Modul-ID, Status und die zufällige Auftragskennung.

**Technik:** Paket `core/internal/dataexport` (nur Go-Standardbibliothek: `archive/zip`, `html/template`), Aufrufe über `core/internal/modcall` (`ExportTarget`, `ExportFileTarget`), keine Migration.
