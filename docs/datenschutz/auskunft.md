# Auskunft (Art. 15 DSGVO)

Wer im Verein ein Konto hat, fordert unter *Konto → Meine Daten* (`/konto/meine-daten`) eine Auskunft über alle Daten an, die Kern und Module über ihn speichern. Für ein Mitglied (auch ohne Konto) tut das die Administration im Abschnitt *Datenauskunft* der Mitgliedsseite, für jedes Konto (auch für Gäste, Konten ohne Mitglied und gesperrte Konten) unter *Verwaltung → Konten → Auskunft* (`/verwaltung/konten/{id}/auskunft`), jeweils mit dem eigenen Recht `core.privacy.manage` („Datenschutzanfragen bearbeiten“, siehe [Rollen](../rollen.md)); `core.members.read` genügt nicht. Ergebnis ist eine ZIP-Datei mit einem lesbaren Bericht auf Deutsch und Englisch und den Daten selbst.

## Ablauf

1. **Anfordern:** `POST` legt einen Auftrag an (`queued`). Je auslösendem Konto und Person (Konto, sonst Mitglied) gibt es höchstens einen laufenden oder abholbereiten Auftrag; ein zweiter ergibt `409 exists`. Die Aufträge verschiedener Auslöser sind getrennt: Startet die Administration eine Auskunft für ein Mitglied, kann die Person trotzdem ihre eigene anfordern und umgekehrt, so hängt das Recht aus Art. 15 nie an einer anderen Person. Höchstens zwei Aufträge laufen gleichzeitig, weitere warten. **Grenze je Person:** Je auslösendem Konto und Person gehen höchstens **3 Starts in 24 Stunden** (gleitendes Fenster); ein vierter ergibt `429 rate_limited` mit `Retry-After` (Sekunden, bis der älteste Start aus dem Fenster fällt), und die Oberfläche nennt die Uhrzeit, ab der es wieder geht. Starts, die mit `failed` enden, zählen nicht; gelöschte zählen, sonst ließe sich die Grenze mit *Jetzt löschen* umgehen. Administration und Person haben getrennte Zähler. Die Zähler liegen nur im Arbeitsspeicher und höchstens 24 Stunden; ein Neustart setzt sie zurück. Das ist hinnehmbar: Art. 12 Abs. 5 DSGVO verlangt Schutz vor exzessiven Anträgen, keine Buchführung darüber. Belegen die Aufträge zu viel Platz in `exports/` (abholbereite mit ihrer Größe, wartende und laufende mit der Obergrenze von 1 GiB, zusammen höchstens 8 GiB), lehnt der Kern neue mit `503 storage_full` ab, damit die Platte mit `core.db` nicht volläuft. Den freien Platz der Platte prüft er nicht.
2. **Sammeln** (`running`, Fortschritt `done`/`total`: ein Schritt für den Kern, einer je Teil eines Moduls):
   - **Kern:** Mitglied (alle Spalten), Konto (Anzeigename, angelegt, gesperrt und warum, Mitglied gelöscht, Passkeys mit Name, Anlage und letzter Nutzung ohne Schlüssel, ob eine Authenticator-App eingerichtet ist, verknüpfte externe Anbieter ohne die Kennung beim Anbieter), Rollen und alle Einträge des [Prüfprotokolls](pruefprotokoll.md), in denen Konto- oder Mitglieds-ID Auslöser oder Ziel ist (seitenweise, vollständig). Aus dem Prüfprotokoll kommen nur `at`, `action`, `target_type`, `actor_type` und `actor_id`; `actor_id` steht nur da, wenn die Person selbst ausgelöst hat, sonst `"other"`. Ziel-IDs und Details fehlen, weil sie Kennungen anderer Personen enthalten können.
   - **Bereiche des Kerns** (je ein eigener Eintrag unter `core/`, nur lesend, ohne Seiteneffekte und ohne Eintrag im Prüfprotokoll):
     - **Postfach** (`core/inbox.json`, auch für ein Mitglied ohne Konto, nicht für ein Konto ohne Mitglied): **alle** Zustellungen an das Mitglied, ohne die Grenze der Postfach-Liste, mit Dokument-ID, Absender, Art, Titel je Sprache, Dateiname, Größe, Weg, Grund, den Zeitpunkten zugestellt, Hinweis, geöffnet, Druckliste und Post und der Frist; je Zustellung die Schritte des Zustellprotokolls (`at`, `event`, aus den Details nur `way`, `reason` und `by`). Dazu die Einwilligung in die digitale Zustellung (`since`, `recorded_by`) mit ihren Ereignissen und, mit Konto, die Wahl im Assistenten. Die PDFs liegen unter `core/inbox/files/<zustell-id>.pdf`; der Kern prüft vorher SHA-256 und Größe wie bei jedem Abruf. Das Lesen für die Auskunft setzt **kein** „geöffnet“ und schreibt kein Ereignis, sonst wäre der Zustellnachweis verfälscht. Prüfwerte (`mac`) fehlen.
     - **Benachrichtigungen** (`core/notifications.json`): alle Benachrichtigungen des Kontos (Quelle, Art, Wichtigkeit, Titel, Text, Link, Eingang, gelesen) und die Stummschaltungen. Die Idempotenz-Schlüssel fehlen: Sie liegen nur als Hash aus Schlüssel und Empfänger vor, höchstens 7 Tage, und lassen sich ohne Schlüssel und Empfänger-Kennung keinem Konto zuordnen.
     - **Push-Geräte** (`core/push.json`): Bezeichnung, Sprache, eingeschaltet, letzte Meldung, letzte Zustellung und **nur der Host** des Push-Dienstes. Endpunkt-URL und die Schlüssel des Browsers fehlen: Sie sind Zustellschlüssel, mit denen jeder, der die ZIP hat, an das Gerät senden könnte. Die Warteschlange lebt höchstens 24 Stunden und fehlt; der Bericht nennt ihre Anzahl.
     - **Kalender** (`core/calendar.json`): nur Termine für dieses Konto allein (alle Felder außer der zufälligen ID) und ob ein Abo-Link besteht, mit Zeitpunkt, nie der Prüfwert des Tokens. Termine für Rollen oder alle sind keine Daten über die Person und fehlen.
     - **Schreibtisch und Kacheln** (`core/desk.json`): die Anordnung des Schreibtischs (Kachel, Position, ausgeblendet), die Kachel-Daten der Module (Modul, Art, Inhalt, letzter Aufruf, Ablauf), auch abgelaufene, die noch nicht bereinigt sind, unter `export_wizard` der gespeicherte Stand des [Export-Assistenten](export.md) und unter `import_wizard` der des [Import-Assistenten](import.md), je mit Zeitpunkt (`null` ohne Stand), und unter `import_list_wizards` die Stände für [Listen von Modulen](import.md#import-in-listen-von-modulen) mit Modul und Liste.
     - **Zähler** (`core/counters.json`): Modul, Zähler, Zahl, letzte Meldung, Ablauf.
     - **Verbundene KI-Anwendungen** (`core/mcp.json`): je Verbindung Adresse, Name und Host der Anwendung, Zeitpunkt der Zustimmung und der letzten Nutzung, Zahl der Aufrufe; nie Token oder Prüfwerte (siehe [MCP-Gateway](mcp.md)).
     - **Abteilungen** (`core/department_memberships.json`, für ein Mitglied, auch ohne Konto): je Zugehörigkeit Kennung, Abteilungspfad (z. B. „Rehasport / Herzgruppe“), Beitragsart, Beginn, Ende und Status `current`/`future`/`past` (siehe [Abteilungen](abteilungen.md)).
     - **Gruppen** (`core/groups.json`, für ein Mitglied, auch ohne Konto): je Gruppe von Hand Kennung, Name und Zeitpunkt der Aufnahme (`source: "manual"`, `added_at`), dazu die Regelgruppen, deren Regel am Tag der Auskunft zutrifft (`source: "rule"`, „aus Regel“; siehe [Gruppen](gruppen.md)).
     - **Rollen mit Geltungsbereich** (`core/scoped_roles.json`, nur mit Konto): je Zuweisung Kennung und Name der Rolle, Kennung und Name der Abteilung und Zeitpunkt der Zuweisung (siehe [Rollen mit Geltungsbereich](rollen-geltungsbereich.md)).
     - **Widerspruch gegen Rundmails** (`core/mail_objection.json`, für ein Mitglied, auch ohne Konto, nur wenn es widersprochen hat): Zeitpunkt und Weg (`link`, `admin` oder `self`), siehe [Rundmail](rundmail.md).
     - **E-Mails von Modulen** (`core/module_mails.json`, für ein Mitglied, nur wenn ein Modul ihm geschrieben hat): je Nachricht Modul, Zeitpunkt, Status und Ende, ohne Betreff, Text oder Schlüssel, siehe [Modulmail](modulmail.md).
     - **E-Mail:** Der Kern führt außer `core/module_mails.json` kein Versandprotokoll je Person (die Einrichtung des Vereinspostfachs betrifft den Verein, Test-Empfänger werden nicht gespeichert). Es gibt deshalb keine eigene Datei; `core/records.json` und der Bericht sagen das ausdrücklich. Änderungen an der Einrichtung (`mail.*`) stehen im Prüfprotokoll-Teil.

     Ohne Konto entfallen alle Bereiche außer dem Postfach. Scheitert ein Bereich, steht er mit eigenem Status im Bericht und in `manifest.json`, und der Auftrag wird trotzdem `ready`; der Teil `core` der API bekommt den schlechtesten Status seiner Bereiche. Nur wenn die Kerndaten (Mitglied, Konto, Rollen, Prüfprotokoll) nicht lesbar sind, endet der Auftrag mit `failed`.
   - **Module:** jedes installierte Modul der Modulverwaltung, auch gestoppte (die erscheinen als „nicht erreichbar“). Der Kern ruft über `modcall` mit Aufruf-Token (siehe [Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md)) `GET /vos/records` (höchstens 1 MiB) und `GET /vos/export?subject=…` (höchstens 32 MiB) auf, mit dem paarweisen `sub`, den das Modul bei der Anmeldung sieht; das Subject ist als Query-Wert escapt. Beide Antworten prüft `sdk/vosconform`, das Verzeichnis gegen den Vertrag, den es nennt (`vos-records.v1` oder `vos-records.v2`); `module` muss die Modul-ID sein. Der Bericht zeigt daraus Zwecke und Fristen, bei v2 auch Empfängerkategorien und Drittlandübermittlungen; `records.json` enthält die ganze Antwort. Jede Datei aus `files` holt der Kern mit `GET /vos/export/files/<id>?subject=…` (`id` als Pfadsegment escapt) und nimmt sie nur auf, wenn Größe und SHA-256 stimmen. Grenzen: 64 MiB je Datei, 256 MiB Dateien je Teil eines Moduls, 1 GiB je ZIP. Kein Modul sieht Daten eines anderen.
   - **Mitglied, mit oder ohne Konto:** Jedes installierte Modul, das Mitglieder kennt (es hatte `core.memberships.read`, `core.register.read` oder eine Import-Liste mit Mitgliedsfeld, Tabelle `erasure_member_modules`, siehe [Löschung](loeschung.md)), fragt der Kern zusätzlich nach dem Mitglied: mit dessen Pseudonym bei diesem Modul und `subject_kind=member`, auch für die Dateien ([Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md#mitglieder-ohne-konto)). Dieser Teil ist ein eigener Teil des Moduls, getrennt vom Teil des Kontos: im ZIP unter `modules/<id>/member/`, im Bericht als „<Modul> – Daten zum Mitglied“, in `manifest.json` als `modules/<id>/member`, in der API mit `"subject_kind":"member"`. Die Antwort muss `"subject_kind":"member"` zurückmelden; sonst steht der Teil mit Status `error` und Code `subject_kind` im Bericht und seine Daten fehlen, denn ein Modul, das das Pseudonym als Subject eines Kontos deutet, fände nichts und spräche von leeren Daten. Die Anfrage enthält nie die Mitglieds- oder Konto-ID.
   - **Fristen:** Jedes Modul hat zusammen mit seinen Dateien höchstens 10 Minuten, alle Module eines Auftrags zusammen höchstens 1 Stunde. Kommt eine Datei gar nicht an (Netz, Zeitlimit), fragt der Kern das Modul nach keiner weiteren Datei; die übrigen stehen als `files_incomplete` im Bericht. Module, die nach Ablauf der Stunde noch nicht gefragt wurden, stehen als `unreachable` darin. So kann ein hängendes Modul die beiden Plätze nicht stundenlang belegen.
   - **Mitglied ohne Konto:** Gefragt werden nur die Module, die Mitglieder kennen, mit dem Teil des Mitglieds; der Bericht sagt das.
3. **Abholen** (`ready`): 24 Stunden ab Fertigstellung (`expires_at`), beliebig oft, nur mit dem Konto, das den Auftrag gestartet hat (in jeder Sitzung dieses Kontos). Danach, nach *Jetzt löschen* (`DELETE`) und bei jedem Start des Kerns ist die Datei weg. Ein fehlgeschlagener Auftrag (`failed`, etwa wenn die Kern-Datenbank nicht antwortet) lässt sich neu anfordern.

Der Stand je Modul und je Bereich des Kerns steht in der Oberfläche, im Bericht und in `manifest.json`.

**Module:**

| Status | Bedeutung |
| --- | --- |
| `ok` | vollständig |
| `unreachable` | nicht erreichbar (Netz, Zeitlimit, gestoppt, keine Adresse) |
| `error` | das Modul meldet einen Fehler nach `vos-error.v1`, etwa `unavailable`; der Code steht dabei. Beim Teil des Mitglieds auch, wenn die Antwort `subject_kind` nicht zurückmeldet (Code `subject_kind`) |
| `invalid` | Antwort verletzt den Vertrag oder nennt ein anderes Modul |
| `too_large` | Export oder Dateien über den Grenzen; was passte, ist enthalten |
| `files_incomplete` | mindestens eine Datei fehlt (Größe oder Prüfsumme stimmte nicht, Datei nicht angekommen oder Frist abgelaufen) |

**Bereiche des Kerns** (Postfach, Benachrichtigungen, Push, Kalender, Schreibtisch und Kacheln, Zähler):

| Status | Bedeutung |
| --- | --- |
| `ok` | vollständig |
| `error` | der Bereich ließ sich nicht lesen und fehlt |
| `too_large` | der Bereich ist über den Grenzen; was passte, ist enthalten |
| `files_incomplete` | mindestens eine Datei fehlt, etwa ein beschädigtes PDF des Postfachs |

Die Grunddaten (Konto, Mitgliedschaft, Prüfprotokoll) haben keinen eigenen Status: Sind sie nicht lesbar, endet der Auftrag mit `failed`. Im Bericht stehen sie deshalb immer als vollständig; der Teil `core` der API trägt den schlechtesten Status der Bereiche.

Liefert ein Modul kein gültiges Verarbeitungsverzeichnis, nimmt der Kern die Daten trotzdem auf, und der Bericht sagt „Zwecke/Fristen nicht verfügbar“. Kein Modul wird still weggelassen.

## Inhalt der ZIP-Datei

| Eintrag | Inhalt |
| --- | --- |
| `bericht.html`, `report.html` | Bericht auf Deutsch und Englisch: Verein, Datum, Anzeigename, Übersicht je Teil und je Bereich des Kerns mit Status, je Bereich die Anzahl der Einträge, je Teil die Verarbeitungen (Zweck, Datenarten, Rechtsgrundlage, Frist, Empfänger; beim Kern und bei Modulen mit `vos-records.v2` dazu Empfängerkategorien und Drittlandübermittlung mit Land, Empfänger, Garantie und Details, Art. 15 Abs. 1 lit. c und Abs. 2 DSGVO), Dateiliste (Anzeigename → Eintrag in der ZIP), Hinweis auf die Rechte nach Art. 16–21 und Kontakt des Vereins (Absenderadresse des Vereinspostfachs, falls eingerichtet). Eigenständiges HTML ohne Skript und ohne externe Quellen, gut druckbar; alle Texte der Module sind escapt. |
| `manifest.json` | Erstellungszeit, Status je Teil, Größe und SHA-256 jedes anderen Eintrags |
| `core/person.json` | Kerndaten (siehe oben) |
| `core/records.json` | Verarbeitungen des Kerns im Format `vos-records.v2` (Mitglieder, Konten, externe Anbieter, Prüfprotokoll, Postfach, Benachrichtigungen, Push, Kalender, Schreibtisch und Kacheln, Zähler, E-Mail ohne Versandprotokoll) |
| `core/inbox.json` | Postfach: Zustellungen mit Schritten, Einwilligung, Wahl im Assistenten |
| `core/inbox/files/<zustell-id>.pdf` | PDFs der Zustellungen |
| `core/notifications.json` | Benachrichtigungen und Stummschaltungen |
| `core/push.json` | Push-Geräte ohne Endpunkt-URL und Schlüssel, Anzahl wartender Zustellungen |
| `core/calendar.json` | Termine nur für das Konto, Abo-Link (nur ob und seit wann) |
| `core/desk.json` | Anordnung des Schreibtischs, Kachel-Daten der Module und Stand des Export- und des Import-Assistenten, auch für Listen von Modulen |
| `core/counters.json` | Zähler der oberen Leiste |
| `core/mcp.json` | Verbindungen zu KI-Anwendungen (MCP-Gateway), ohne Token |
| `core/department_memberships.json` | Zugehörigkeiten zu Abteilungen mit Pfad, Beitragsart, Beginn, Ende und Status |
| `core/groups.json` | Gruppen von Hand mit Zeitpunkt der Aufnahme und die heute greifenden Regelgruppen |
| `core/scoped_roles.json` | Rollen mit Geltungsbereich: Rolle, Abteilung, Zeitpunkt |
| `core/mail_objection.json` | Widerspruch gegen Rundmails: Zeitpunkt und Weg |
| `modules/<id>/export.json` | Antwort des Moduls, byteweise unverändert |
| `modules/<id>/records.json` | Verarbeitungsverzeichnis des Moduls |
| `modules/<id>/files/<datei-id>` | Dateien des Moduls |
| `modules/<id>/member/…` | dasselbe für den Teil des Mitglieds (`export.json`, `records.json`, `files/<datei-id>`) |

Einträge entstehen nur aus festen Namen, Modul-IDs nach dem Muster des Manifests, Datei-IDs nach dem Muster des Vertrags und, im Kern, aus Bereichsnamen (`[a-z]+`) und Zustell-IDs (UUID). Der Dateiname, den die Person vergeben hat (`name`), und der Titel eines Dokuments erscheinen nur escapt im Bericht und werden nie zum Pfad: Kein Eintrag beginnt mit `/` oder enthält `..`. Alle Dateien zählen zur Grenze von 1 GiB.

## API

| Aufruf | Antwort |
| --- | --- |
| `POST /api/v1/data-export` | `202` mit Status, `409 exists`, wenn schon ein Auftrag besteht, `429 rate_limited` mit `Retry-After` nach 3 Starts in 24 Stunden, `503 storage_full`, wenn kein Platz ist |
| `GET /api/v1/data-export` | `200` mit Status, `200` mit `null` ohne eigenen Auftrag (kein Auftrag ist ein normaler Zustand, Browser melden jede 4xx-Antwort als Fehler) |
| `DELETE /api/v1/data-export` | `204`, `404 not_found` |
| `GET /api/v1/data-export/download` | die ZIP-Datei mit `Content-Disposition: attachment; filename="auskunft-JJJJ-MM-TT.zip"`, `404 not_found`, wenn nichts abholbereit ist |
| dieselben unter `/api/v1/data-export/members/{id}` | für das Mitglied `{id}`, Recht `core.privacy.manage` (`403 forbidden`); unbekanntes Mitglied `404 not_found`. `POST` und `GET …/download` verlangen zusätzlich eine frisch bestätigte Sitzung (`403 reauth_required`) |
| `GET /api/v1/data-export/members/{id}/download/check` | `204`, wenn die Datei abholbereit ist, sonst wie `…/download`, ohne Eintrag im Prüfprotokoll. Die Oberfläche fragt so vorab, damit der Bestätigungsdialog vor dem Herunterladen erscheint |
| dieselben unter `/api/v1/data-export/accounts/{id}` | für das Konto `{id}`, jeder Art und auch gesperrt (etwa ein Gast ohne Gastgeber in seiner Frist von 7 Tagen, der *Meine Daten* nicht mehr erreicht). Recht `core.privacy.manage` (`403 forbidden`), unbekanntes Konto `404 not_found`; `POST`, `GET …/download` und `GET …/download/check` verlangen eine frisch bestätigte Sitzung, `GET` und `DELETE` nicht. Gehört das Konto zu einem Mitglied, ist es dieselbe Person wie unter `members/{id}`: derselbe Auftrag, ein zweiter Start ergibt `409 exists`. Gäste erreichen diese Routen nicht (Freigabeliste `auth.GuestRoutes`) |

Status: `{"status": "queued|running|ready|failed", "done", "total", "created_at", "finished_at", "expires_at", "no_account", "parts": [{"part": "core|module", "module", "subject_kind", "status", "error"}]}`; `subject_kind` steht nur beim Teil eines Moduls über das Mitglied (`"member"`). `parts` ist erst bei `ready` gefüllt. Ohne Sitzung `401 unauthenticated`. Jede Antwort hat `Cache-Control: no-store`. Einen fremden Auftrag sieht niemand: Er ist für alle Konten außer dem auslösenden `404`.

**Frische Bestätigung:** Die Auskunft für ein Mitglied oder ein Konto gibt die vollständige Akte heraus, weit mehr als `core.members.read`. Deshalb verlangen Start und Download für ein Mitglied oder Konto eine frische Bestätigung mit Passkey oder Code, wie andere heikle Vorgänge im Kern. Die eigene Auskunft verlangt sie nicht: Ein Konto ohne zweiten Faktor ist nie frisch bestätigt und verlöre sonst sein Recht aus Art. 15. Die Oberfläche fragt alle 2 Sekunden nach, solange der Auftrag `queued` oder `running` ist.

## Datenschutz

**Zweck:** Erfüllung des Auskunftsrechts der Person (Art. 15 DSGVO), Rechtsgrundlage Art. 6 Abs. 1 lit. c DSGVO.

**Speicherung und Frist:** Der Auftragsstand und die Zähler der Grenze je Person (höchstens 24 Stunden) liegen nur im Arbeitsspeicher des Kerns und enden mit dem Neustart. Die ZIP-Datei liegt 24 Stunden in `<data_dir>/exports/` (Ordner `0700`, Datei `0600`) und ist die heikelste Datei des Systems. Der Kern löscht sie nach Ablauf (Prüfung stündlich und bei jedem Abruf), nach `DELETE` und beim Start; dabei entfernt er alles in `exports/`, was zu keinem laufenden oder abholbereiten Auftrag gehört. Das Backup nimmt den Ordner nicht mit (es sichert nur `core.db`, `core.key` und die PDFs des Postfachs, siehe [Backup](../backup.md)).

**Wer sieht was:** Ein Auftrag gehört dem Konto, das ihn gestartet hat, nicht einer einzelnen Sitzung: Nur dieses Konto sieht Stand und Datei, in jeder seiner Sitzungen. Gibt die Administration eine Auskunft für ein Mitglied oder Konto heraus, lädt sie die Datei herunter und übergibt sie auf sicherem Weg; eine Zustellung ins Postfach folgt später. Die Auskunft für ein Mitglied gibt der Administration mit `core.privacy.manage` auch die PDFs des Postfachs: Das ist Teil der Auskunft und mit `dataexport.downloaded` protokolliert, einen zusätzlichen Eintrag `inbox.document_read` gibt es dafür nicht. Module sehen nur ihr eigenes paarweises Subject bzw. das Pseudonym des Mitglieds bei ihnen.

**Prüfprotokoll:** `dataexport.requested` (Auslöser: anfordernde Person), `dataexport.completed` (Auslöser `system/dataexport`, Details `result` = `ready` oder `failed` und je Status die Anzahl der Teile, etwa `ok=3`, `unreachable=1`), `dataexport.downloaded` (vor der Auslieferung geschrieben), `dataexport.deleted` (Auslöser: anfordernde Person) und `dataexport.expired` (Auslöser `system/dataexport`). Ziel ist `principal/<konto-id>`, für ein Mitglied ohne Konto `member/<mitglieds-id>`. Die Einträge folgen der Frist des [Prüfprotokolls](pruefprotokoll.md).

**Anrede:** Die Oberfläche duzt wie der Rest von VereinOS, der Bericht siezt. Er ist ein eigenständiges Auskunftsschreiben, das die Person womöglich an Dritte weitergibt, etwa an eine Aufsichtsbehörde oder einen Anwalt; dafür passt die förmliche Anrede. Wer den Bericht ändert, behält das bei.

**Nie** in Logs, Fehlermeldungen oder im Prüfprotokoll: das Subject, das Request-Target mit Query, Dateinamen, Titel, Endpunkte und Inhalte. Logs nennen höchstens Modul-ID, Bereichsname, Status und die zufällige Auftragskennung.

**Technik:** Paket `core/internal/dataexport` (nur Go-Standardbibliothek: `archive/zip`, `html/template`), Aufrufe über `core/internal/modcall` (`ExportTarget`, `ExportFileTarget`), keine Migration. Die Bereiche lesen reine Lesefunktionen `ExportOf` der Kernpakete (`inbox`, `notify`, `push`, `calendar`, `desk`, `tiles`, `counters`) und `inbox.OpenForExport`; `dataexport` importiert keines davon, `core/cmd/vos-core/dataexport_wiring.go` verbindet sie. Module sehen nichts davon.
