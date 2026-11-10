# Verarbeitungsverzeichnis: Prüfprotokoll (Kern)

**Zweck:** Nachweis, wer wann welche Verwaltungsaktion ausgelöst hat (Rechenschaftspflicht, Art. 5 Abs. 2 DSGVO), und Erkennen von Missbrauch (Sicherheit der Verarbeitung, Art. 32 DSGVO).

**Betroffene:** Personen, die Verwaltungsaktionen auslösen (Vorstand, Admins), und Personen, die eine Aktion betrifft (z. B. Mitglieder).

**Datenarten:** Zeitpunkt (UTC, sekundengenau), Art und Kennung des Auslösers (Person, Modul, System), Aktionsname (z. B. `member.create`), Art und Kennung des Ziels, knappe Details (Feldnamen, Zähler, Kennungen). Kennungen sind Pseudonyme. **Nicht** gespeichert werden Namen, E-Mail- oder Postadressen, Bankdaten, alte oder neue Feldwerte, IP-Adressen.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. c DSGVO (Nachweispflicht aus Art. 5 Abs. 2 und Art. 32) und lit. f (berechtigtes Interesse des Vereins an sicherer, missbrauchsfreier Verwaltung).

**Frist:** Standard 365 Tage – Auswertungszyklus ist das Geschäftsjahr (Kassenprüfung, Entlastung des Vorstands). Einstellbar von 90 Tagen (Missbrauch muss nach Bemerken noch prüfbar sein) bis 3 Jahre (regelmäßige Verjährung, § 195 BGB). Ältere Einträge löscht der Kern automatisch, und zwar immer einen zusammenhängenden Anfang des Protokolls: alles vor dem ältesten Eintrag, der noch in der Frist liegt. Wurde die Uhr zurückgestellt, bleibt ein alter Eintrag hinter einem jüngeren bis zur nächsten Bereinigung stehen. Jede Bereinigung wird als `audit.purge` (Auslöser System `audit`) protokolliert, mit `count` (Anzahl gelöschter Einträge) und, wenn etwas gelöscht wurde, dem Anker `first_seq` (ältester verbliebener Eintrag oder der Bereinigungseintrag selbst) und `prev` (Prüfwert des letzten gelöschten Eintrags). Die Prüfwerte werden mit ihrem Eintrag gelöscht.

**Empfänger:** keine. Einsicht nur für berechtigte Personen im Verein (Vorstand, Datenschutzbeauftragte) über den Kern. Module schreiben nur über die Kern-Schnittstelle und lesen nicht.

**Schutz:** Einträge können nicht geändert oder überschrieben und vor Ablauf von 90 Tagen nicht gelöscht werden (Absicherung in der Datenbank gegen Fehler und versehentliche Befehle). Datenbankdatei nur für den Kern lesbar (0600).

Zusätzlich sind die Einträge verkettet: Jeder trägt einen Prüfwert (HMAC-SHA256) über seinen Inhalt und den Prüfwert seines Vorgängers. Der Schlüssel dafür wird aus `core.key` abgeleitet und liegt nicht in der Datenbank. `vos-core audit verify` zeigt, ob und ab welchem Eintrag die Kette gebrochen ist (siehe [Konfiguration – Prüfprotokoll prüfen](../konfiguration.md#prüfprotokoll-prüfen)). Die Prüfwerte sind keine personenbezogenen Daten und keine Geheimnisse; für sie gilt die Frist ihres Eintrags.

Grenzen des Schutzes:

- Die Kette erkennt Änderungen, eingefügte und fehlende Einträge in Kopien der Datenbank und durch alle, die `core.key` nicht haben.
- Wer den laufenden Server samt Datenordner übernimmt, kann die Kette neu berechnen.
- Wer nur die neuesten Einträge löscht, fällt nicht auf.
- Geht `core.key` verloren, ist der alte Bestand nicht mehr prüfbar. Der Kern legt dann einen neuen Schlüssel an, und die Prüfung bricht schon am ältesten Eintrag, der noch mit dem alten Schlüssel verkettet ist, bis dieser Bestand mit der Frist wegfällt.
- Einträge von vor der Verkettung (vor Migration `0012`) haben keinen Prüfwert. Sie dürfen nur am Anfang stehen und fallen mit der Frist weg.

**Auskunft (Art. 15):** Alle Einträge, in denen die Kennung einer Person Auslöser oder Ziel ist, werden vollständig ausgegeben (seitenweise abgerufen, ohne Obergrenze).

**Löschung (Art. 17):** Einträge bleiben bis Fristende bestehen (Art. 17 Abs. 3 lit. b und e: Nachweispflicht, Rechtsansprüche). Nach Löschung des Mitglieds kennt der Kern die Zuordnung Kennung → Person nicht mehr; die Einträge sind dann praktisch anonym. Die Löschung selbst wird protokolliert.

**Aktionen des Mitgliederbereichs:** Ziel ist immer `member/<id>`.

| Aktion | Auslöser | Details |
|--------|----------|---------|
| `member.create` | Person | keine; beim [Import](../import.md) `source` = `import` |
| `member.update` | Person | `fields`: Namen der tatsächlich geänderten Felder, keine Werte |
| `member.leave` | Person | `replaced=true`, wenn ein Austrittsdatum ersetzt wird |
| `member.leave_cancel` | Person | keine (kein Datum); ein künftiger Austritt wurde zurückgenommen |
| `member.erase` | System `members` | `reason=retention` (Löschung nach Fristablauf), ein Eintrag je Mitglied |

Mitgliederänderungen und ihr Eintrag werden in einer Transaktion gespeichert: ohne Eintrag keine Änderung. Lesezugriffe werden nicht protokolliert. Einzelheiten unter [Mitglieder – Prüfprotokoll](../mitglieder.md#prüfprotokoll).

**Aktionen der Löschung** (Auslöser System `erasure`, Ziel `account/<id>` bzw. `member/<id>`): `erasure.start`, `erasure.part` und `erasure.done`, Details unter [Löschung über Kern und Module](loeschung.md#prüfprotokoll). Nie mit der Kennung bei einem Modul.

**Aktion der Vereinsdaten:** `club.update` (Auslöser: Person, Ziel `club/club`, Detail `fields` = Namen der geänderten Felder `name`/`color`, nie die Werte), in derselben Transaktion wie die Änderung; ein Aufruf ohne Änderung und der Stand des Einrichtungsassistenten erzeugen keinen Eintrag. Siehe [Verein](../verein.md).

**Aktion der Angaben zum Verantwortlichen:** `privacy.controller_update` (Auslöser: Person mit `core.privacy.manage`, Ziel `privacy_controller/privacy_controller`, Detail `fields` = Namen der geänderten Felder aus `address`, `representation`, `contact`, `dpo_appointed`, `dpo_contact`, nie die Werte), in derselben Transaktion wie die Änderung; unverändertes Speichern erzeugt keinen Eintrag. Siehe [Verarbeitungsverzeichnis](verzeichnis.md#angaben-zum-verantwortlichen).

**Aktionen des Postfachs** (Auslöser: Person mit `core.inbox.manage`, siehe [Postfach](../postfach.md)): `inbox.document_read` (Ziel `inbox_document/<id>`, der Vorstand hat das PDF abgerufen; vor der Auslieferung geschrieben), `inbox.postal_sent` (Ziel `inbox_delivery/<id>`, Detail `document`; Postversand vermerkt, in derselben Transaktion), `inbox.consent_set` (Ziel `member/<id>`, Detail `consent` = `given` oder `withdrawn`; Einwilligung vom Papierformular, in derselben Transaktion), `inbox.board_delivered` (Ziel `inbox_document/<id>`, Details nur die Zahlen `digital` und `print`, nie Titel oder Namen; der Vorstand hat in der Verwaltung ein Dokument zugestellt, in derselben Transaktion wie Dokument und Zustellungen; eine Wiederholung mit demselben Schlüssel schreibt nichts). Was Mitglieder selbst tun (herunterladen, einwilligen), steht nicht hier, sondern in der Nachweiskette des Postfachs.

**Aktionen der Backups** (Auslöser System `cli`, Ziel `backup/<dateiname>`, siehe [Backup](../backup.md)): `backup.create` (Details `size` in Bytes und `schema_version`), `backup.restore` (Details `created_at` des eingespielten Backups und `schema_version`; geschrieben in die wiederhergestellte Datenbank).

**Aktionen der Modulverwaltung** (Ziel `module/<id>`, siehe [Supervisor – Verwaltung im Kern](../supervisor.md#verwaltung-im-kern)): `module.install_requested` und `module.remove_requested` (Auslöser: Person mit `core.modules.manage`, Detail `purge`; geschrieben, bevor der Supervisor gefragt wird: ohne Eintrag kein Auftrag), `module.job_started` (Auslöser: dieselbe Person, Details `job`, `action`, `purge`, `request` = Nummer des Antrags-Eintrags; nach Annahme durch den Supervisor) und `module.job_finished` (Auslöser: dieselbe Person, Details `job`, `action`, `purge`, `result`, `code` und `reported_by` = `system`, denn der Kern schreibt den Eintrag, sobald er das Ergebnis des Supervisors sieht). Fehlertexte, Pfade oder Moduldaten stehen nie in den Details. Weil die Person Auslöser ist, findet die Auskunft (Art. 15) alle drei Einträge eines Auftrags, auch sein Ende. Installiert die Oberfläche ein Modul mit Oberfläche, folgen nach `module.job_started` `oidc.client_set` (Details: Zahl der Redirect-URIs und Rechte, dazu `permissions` mit den Kern-Berechtigungen aus dem Manifest, sortiert und mit Komma getrennt, bei einer langen Liste fortgesetzt in `permissions_2` …; keine Personendaten) und `ingress.set` (Auslöser dieselbe Person), beim Entfernen `oidc.client_remove`; nach einer fehlgeschlagenen Installation räumt der Kern selbst auf: `oidc.client_remove` mit derselben Person als Auslöser und den Details `job` und `reported_by` = `system`. Kein Eintrag enthält das Client-Secret.

Fehlgeschlagene Anmeldungen ohne Konto (`auth.login_failed`, Auslöser System `auth`) werden je Grund und Minute gezählt: der erste Fehlschlag sofort als eigener Eintrag (`count=1`), alle weiteren derselben Minute danach als ein Sammeleintrag mit `count` und `minute` (siehe [Anmeldung](anmeldung.md)). So kann niemand das Protokoll mit anonymen Anfragen fluten.

**Aktionen der Auskunft** (Ziel `principal/<konto-id>`, für ein Mitglied ohne Konto `member/<mitglieds-id>`, siehe [Auskunft](auskunft.md)): `dataexport.requested`, `dataexport.downloaded` und `dataexport.deleted` (Auslöser: die Person, die den Auftrag gestartet hat; `downloaded` vor der Auslieferung geschrieben), `dataexport.completed` (Auslöser System `dataexport`, Details `result` = `ready` oder `failed` und je Status die Anzahl der Teile, etwa `ok=3`) und `dataexport.expired` (Auslöser System `dataexport`). Subject, Dateinamen und Inhalte stehen nie in den Details.

**Aktionen des Exports** (siehe [Export](../export.md)): `export.members`, `export.roles`, `export.role_assignments` und `export.calendar` (Auslöser: Person mit den Rechten der Datenart – bei `export.calendar` jedes aktive Konto – in frisch bestätigter Sitzung, auch über `vos export`, kein Ziel, Details `format` = `xlsx`/`csv`/`json`/`vcard`/`ics`, `columns` = die gewählten Spaltenschlüssel mit Komma und `count` = Zahl der Zeilen; nur bei `export.members` zusätzlich `status` = `active`/`left`/`all`), genau einer je Download und vor dem ersten Byte geschrieben: ohne Eintrag kein Export. Nie Namen, Mitglieds- oder Konto-IDs, Termintitel oder Orte; die Prüfung `…/check` und der Stand des Assistenten schreiben nichts. Moduldaten schreiben `export.module` (Auslöser: Person mit dem Recht `right` der Art aus dem Manifest, frisch bestätigt) mit `format` = `xlsx`/`csv`/`json`, `columns`, `module` (Modul-ID), `kind` (Art aus `provides.exports`) und `count` = `total` der ersten Seite (der Kern prüft es und bricht ab, wenn das Modul mehr Zeilen liefert, `count` ist also eine Obergrenze); der Eintrag entsteht erst, wenn das Modul die erste Seite geliefert hat, sonst gibt es weder Eintrag noch Datei. Nie Zellwerte und nie das paarweise Subject.

**Aktion des Imports** (siehe [Import](../import.md)): `import.members` (Auslöser: Person mit `core.members.write` in frisch bestätigter Sitzung, kein Ziel, Details `count_created`, `count_updated` und `count_skipped` = Zahl der angelegten, der an ihrer ID erkannten und geänderten und der übersprungenen – schon vorhandenen oder unveränderten – Mitglieder, `columns` = die zugeordneten Zielfelder mit Komma, `rows` = Zahl der Datenzeilen der Datei), genau einer je Import und in derselben Transaktion wie die Mitglieder: Schlägt der Import fehl, gibt es weder Mitglieder noch Änderungen noch Eintrag. Jedes angelegte Mitglied hat zusätzlich `member.create`, jedes geänderte `member.update` (Detail `fields`), jeder eingetragene oder ersetzte Austritt `member.leave` (beim Ersetzen `replaced=true`), alle mit dem Detail `source=import`. Nie Namen, Daten, alte oder neue Werte oder Dateinamen; die Vorschau und der Stand des Assistenten schreiben nichts.

**Aktionen des KI-Gateways** (siehe [KI-Gateway](ki.md)): `ai.settings.set` und `ai.settings.remove` (Auslöser `system/cli` aus der CLI oder `user/<konto>` aus der Oberfläche mit `core.ai.manage`, Ziel `ai/ai`, Details `kind`, `host`, `model`, `country`, `tasks`, `api_key` = `yes`/`no`, nie der Schlüssel) und `ai.call` genau einmal je Aufruf eines KI-Anbieters, auch beim Test (Ziel `ai_task/<aufgabe>` bzw. `ai_task/test`, Details `task`, `kind`, `outcome` = `ok`, `timeout`, `provider_error`, `invalid`, `too_large` oder `busy`, `duration_ms`, `bytes_out`, `bytes_in`, `pseudonyms` = Zahl der Platzhalter). Nie Prompt, Antwort oder Werte.

**Aktionen des Web-Terminals** (siehe [Supervisor – Terminal](../supervisor.md#kern-websocket-und-coresock)): `terminal.started` (Auslöser: Person mit `core.terminal.use` in frisch bestätigter Sitzung, Ziel `terminal/<sitzung>`, keine Details; geschrieben, bevor der Supervisor gefragt wird: ohne Eintrag kein Terminal) und `terminal.ended` (Auslöser dieselbe Person, dasselbe Ziel, Details `reason`, `duration_s`, `bytes_in` und `bytes_out`), genau ein Paar je Sitzung. `<sitzung>` sind 16 Hex-Zeichen, die der Kern selbst vergibt, weil die Kennung des Containers beim ersten Eintrag noch nicht feststeht. Nie Befehle, Eingaben, Ausgaben oder das Token.

**Technik:** Tabelle `audit_log` in der Kern-Datenbank (Migrationen `0003_audit_log.sql`, `0012_audit_chain.sql`), Paket `core/internal/audit`. Auskünfte nach Art. 15 laufen über die Indizes auf Auslöser und Ziel, ohne die ganze Tabelle zu lesen.
