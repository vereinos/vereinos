# Postfach mit Zustellnachweis

Der Verein muss Mitgliedern rechtlich wichtige Dokumente zustellen – die Einladung zur Mitgliederversammlung, einen Beitragsbescheid, eine Kündigungsbestätigung – und später beweisen können, **was wann wem** zugestellt wurde. Dafür hat der Kern ein Postfach: Module legen ein PDF unveränderbar im Postfach der Mitglieder ab, und der Kern protokolliert manipulationssicher „zugestellt“, „Hinweis versandt“ und „geöffnet“. Wer keine digitale Zustellung hat, kommt nachweisbar auf die **Druckliste** des Vorstands. So bleibt niemand unbemerkt ohne das Dokument.

Vorbild ist das elektronische Postfach im Online-Banking: Laut EuGH (C-375/15, BAWAG) gilt eine Ablage im Portal nur dann als übermittelt, wenn der Absender aktiv darauf hinweist. Daraus folgen der eigene Schritt „Hinweis versandt“ und die Druckliste für ungeöffnete Dokumente.

Datenschutz: [Verarbeitungsverzeichnis Postfach](datenschutz/postfach.md). Für Modul-Entwickler: [sdk/inbox.md](../sdk/inbox.md).

## Ablauf

1. Ein Modul mit dem Recht `core.inbox.deliver` schickt ein PDF an ein Mitglied (über dessen Konto) oder an alle aktiven Mitglieder.
2. Der Kern entscheidet **je Mitglied in derselben Transaktion** den Weg:
   - **digital**, wenn das Mitglied aktiv ist, ein Konto hat, das nicht gesperrt ist, und in die digitale Zustellung eingewilligt hat;
   - sonst **Post**: Das Dokument kommt sofort auf die Druckliste, mit Grund `no_account` (kein oder ein gesperrtes Konto) oder `no_consent` (keine Einwilligung).
3. Für jede digitale Zustellung schickt der Kern einen **Hinweis** als Benachrichtigung („Neues Dokument im Postfach“, Quelle `core.inbox`). Die Benachrichtigung lässt sich nicht stummschalten. Sie geht über eine Outbox: Die Zeile entsteht im selben Commit wie die Zustellung, ein Hintergrundlauf sendet sie, schreibt „Hinweis versandt“ und löscht die Zeile. Fällt der Kern dazwischen aus, holt der nächste Start den Hinweis nach – genau einmal. Bei Fehlern wiederholt der Lauf mit wachsendem Abstand (1 Minute, dann doppelt so lang, höchstens 6 Stunden).
4. **Geöffnet** heißt: Das Konto des Mitglieds selbst hat die Datei vollständig heruntergeladen. Gezählt wird nur der erste Abruf. Abrufe durch den Vorstand zählen nicht.
5. Bleibt ein digitales Dokument `print_after_days` Tage (Standard 7, vom Modul 0–30 wählbar) ungeöffnet, kommt es **zusätzlich** auf die Druckliste (Grund `unopened`). Wird es vor dem Postversand doch noch geöffnet, ist der Posten nicht mehr offen. Posten ohne Einwilligung bleiben offen, bis der Vorstand den Postversand vermerkt.
6. Der Vorstand druckt die Liste, schickt die Briefe und vermerkt den **Postversand** je Posten. Danach ist der Posten nicht mehr offen.

Ein Mitglied ohne Einwilligung, aber mit Konto sieht seine Dokumente trotzdem im Portal; zugestellt wird ihm per Post.

## Für Mitglieder

- **Postfach** (`/postfach`, Navigationspunkt „Postfach“): die Dokumente, neueste zuerst, mit „Herunterladen“ und je Dokument einem kleinen Protokoll (zugestellt, Hinweis versandt, geöffnet). Ungeöffnete tragen „Neu“. Der Link aus dem Hinweis (`/postfach/<id>`) öffnet das Dokument mit seinem Protokoll.
- **Zähler** in der oberen Leiste (Postfach-Symbol) und Abschnitt **Neu** des Schreibtischs: die ungeöffneten Dokumente.
- **Einwilligungs-Assistent:** Solange keine Einwilligung vorliegt, steht er oben im Postfach. Er erklärt: „Dokumente des Vereins gelten als zugestellt, wenn sie hier liegen und du benachrichtigt wurdest.“ Knöpfe:
  - **Einwilligen** – ab jetzt digitale Zustellung.
  - **Später** – der Schreibtisch erinnert unter „Offene Assistenten“ daran.
  - **Jetzt nicht** – kein Hinweis mehr. Jederzeit wieder startbar im Menü (Profil → „Digitale Zustellung“) oder im Postfach mit „Digitale Zustellung einrichten“.
- **Widerruf** im Postfach unter „Digitale Zustellung“ (mit Rückfrage). Danach kommt wieder Post. Bereits zugestellte Dokumente bleiben zugestellt.

Ausgetretene sehen ihr Postfach nicht mehr, weil ihr Konto gesperrt ist. Auskunft (Art. 15 DSGVO) bekommen sie über den Vorstand.

## Für den Vorstand

Die Verwaltungsoberfläche (Druckliste, Zustellprotokoll, Einwilligung vom Papierformular) folgt in einem eigenen Schritt. Die APIs gibt es schon; sie brauchen das Recht `core.inbox.manage` (Standard: `admin`, siehe [Rollen](rollen.md)):

| Aufruf | Wirkung |
| --- | --- |
| `GET /api/v1/inbox/admin/print-list` | offene Druckposten, älteste zuerst: Name des Mitglieds, Dokument, Grund `no_consent`, `no_account` oder `unopened`. Setzt vorher fällige ungeöffnete Zustellungen auf die Liste. |
| `POST /api/v1/inbox/admin/deliveries/{id}/postal` | Postversand vermerken (`postal_sent`). Ein zweiter Aufruf ändert nichts; `409 not_listed`, wenn der Posten nicht auf der Liste steht. |
| `GET /api/v1/inbox/admin/documents/{id}/protocol` | Dokument (Hash, Größe, Frist) mit allen Zustellungen: wer, welcher Weg, wann zugestellt, Hinweis, geöffnet, gedruckt, per Post. |
| `GET /api/v1/inbox/admin/documents/{id}/file` | das PDF. Zählt nicht als geöffnet, steht als `inbox.document_read` im Prüfprotokoll. |
| `PUT /api/v1/inbox/admin/members/{id}/consent` mit `{"given": true\|false}` | Einwilligung vom Papierformular erfassen oder widerrufen (`inbox.consent_set` im Prüfprotokoll). Erteilen nur für aktive Mitglieder. |

Postversand und Einwilligung stehen außerdem im Prüfprotokoll (`inbox.postal_sent`, `inbox.consent_set`).

## Mitglieder-API

Alle Aufrufe mit der Sitzung des Kerns, Antworten mit `Cache-Control: no-store`. Ein fremdes oder unbekanntes Dokument bekommt dasselbe `404 not_found`.

| Aufruf | Antwort |
| --- | --- |
| `GET /api/v1/inbox` | `{"items": [{"id", "source", "kind", "title", "filename", "size", "way", "deliveredAt", "hintAt"?, "openedAt"?}], "unopened": n}` |
| `GET /api/v1/inbox/{id}/file` | das PDF mit `Content-Type: application/pdf`, `Content-Disposition: attachment` (Dateiname bereinigt), `X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox; default-src 'none'`, `Cache-Control: no-store` |
| `GET /api/v1/inbox/{id}/protocol` | `{"document": {…}, "events": [{"event", "at", "reason"?}]}` |
| `GET /api/v1/inbox/consent` | `{"member": bool, "given": bool, "since"?, "by"?: "self"\|"admin", "prompt": "open"\|"later"\|"dismissed"}` |
| `PUT /api/v1/inbox/consent` mit `{"given": bool}` oder `{"prompt": "open"\|"later"\|"dismissed"}` | der neue Stand; `409 no_member`, wenn das Konto zu keinem aktiven Mitglied gehört |

Vor jeder Auslieferung prüft der Kern den Hash der Datei. Weicht er ab oder fehlt die Datei, kommt `500` und eine Logzeile mit der Dokument-ID, ohne Personendaten.

## Ablage und Grenzen

- Die PDFs liegen unter `<data_dir>/inbox/<sha256>.pdf` (Rechte `0400`; erst temporär geschrieben, dann `fsync` und umbenannt). Hash und Größe stehen in der Datenbank. Gleicher Inhalt liegt nur einmal da: Eine Einladung an 300 Mitglieder ist eine Datei.
- **Warum nicht in der Datenbank:** SQLite und die Sicherungen bleiben klein und schnell (Leitplanken Performance und Ressourcen). Die Unveränderbarkeit sichern Hash und Kette, nicht der Speicherort. **Das Verzeichnis `inbox` gehört zur Sicherung** wie `core.db` und `core.key`.
- Nur PDF (Beginn `%PDF-`), höchstens 10 MiB je Datei. `inbox_quota_mb` (Standard 2048) begrenzt alle PDFs zusammen; darüber antwortet der Kern `507 quota_exceeded` (siehe [Konfiguration](konfiguration.md)). Ein abgelehntes PDF hinterlässt keine Datei.
- Dateien ohne Dokument (etwa nach einem Absturz mitten im Hochladen) entfernt die tägliche Bereinigung, wenn sie älter als eine Stunde sind.

## Aufbewahrung

Zustellung, Ereignisse und Datei bleiben bis zum **31. Dezember des Zustelljahres plus `retain_years`**, auch wenn das Mitglied vorher gelöscht wird. Standard sind 3 Jahre (regelmäßige Verjährung, §§ 195, 199 BGB). Ein Modul darf bis 10 Jahre wählen, wenn das Dokument steuerlich oder handelsrechtlich aufzubewahren ist (§ 147 AO, § 257 HGB: Bücher 10, Buchungsbelege 8 seit dem BEG IV, Geschäftsbriefe 6 Jahre). Das Postfach ist der Zustellnachweis, nicht das Buchhaltungsarchiv des Moduls.

Danach löscht die tägliche Bereinigung Dokument, Zustellungen, Ereignisse und Datei (`secure_delete`, Checkpoint des WAL) und schreibt einen Bereinigungseintrag als Anker in die Kette. Datenbank-Trigger verhindern Änderungen an Dokumenten und Ereignissen und jedes Löschen vor der Frist. Die Einwilligung verschwindet mit dem Mitglied (siehe [Datenschutz](datenschutz/postfach.md)).

## Prüfen

Jedes Ereignis (`delivered`, `hint_sent`, `opened`, `print_listed`, `postal_sent`, `consent_given`, `consent_withdrawn`, `purge`) trägt einen HMAC-SHA256 über seinen Inhalt, den Hash des Dokuments und den Prüfwert seines Vorgängers; jede Dokumentzeile trägt einen eigenen. Der Schlüssel kommt per HKDF aus `core.key` (Info `vereinos inbox v1`) und liegt nicht in der Datenbank. Geprüft wird lokal auf dem Server, als Dienstbenutzer:

```
$ sudo -u vereinos vos-core inbox verify
inbox intact: 12 documents, 11 files, 3504 deliveries, 9871 events
```

Der Befehl prüft jede Dokumentzeile, jede PDF-Datei gegen ihren Hash, die Kette der Ereignisse und ob jede Zustellung zu ihren Ereignissen passt. Bei einem Bruch nennt er nur Stelle und Grund, nie Inhalte, und endet mit Exit-Code 3:

```
inbox broken at event 2001: mac_mismatch
Next: keep a copy of core.db, core.key and the directory inbox and change or delete nothing. See docs/postfach.md, section "Prüfen".
```

| Grund | Bedeutung |
| --- | --- |
| `mac_mismatch` | Das Ereignis wurde geändert oder eingefügt, oder der Hash seines Dokuments passt nicht mehr. |
| `prev_mismatch` | Das Ereignis setzt die Kette nicht fort (ein Ereignis wurde ersetzt). |
| `missing_events` | Vor diesem Ereignis fehlen Ereignisse, die keine Bereinigung gelöscht hat. |
| `document_changed` | Eine Dokumentzeile wurde geändert. |
| `document_missing` | Ein Ereignis oder eine Zustellung nennt ein Dokument, das fehlt. |
| `file_missing`, `file_changed` | Das PDF fehlt oder sein Inhalt passt nicht zum gespeicherten Hash. |
| `delivery_mismatch` | Eine Zustellung passt nicht zu ihren Ereignissen (Mitglied, Weg oder ein Zeitpunkt geändert, ein Ereignis fehlt). |

Exit-Codes, Benutzer und Hinweise zu Migrationen und Kopien wie bei `vos-core audit verify` (siehe [Prüfprotokoll prüfen](konfiguration.md#prüfprotokoll-prüfen)). Was tun bei Bruch: Kopie von `core.db`, `core.key` und `inbox/` sichern und nichts ändern; der Vorstand entscheidet über das weitere Vorgehen. **Grenzen:** Wer nur die neuesten Ereignisse löscht, fällt nicht auf. Wer den laufenden Server samt Datenordner übernimmt, kann die Kette neu berechnen.

## Mustertexte

Vor Gebrauch rechtlich prüfen lassen. Der Verein hat entschieden: Die Satzung erlaubt die elektronische Zustellung, und jedes Mitglied willigt zusätzlich selbst ein (im Portal oder auf Papier). Ohne Einwilligung kommt Post. Das ist rechtlich am sichersten, weil der Zugang sonst bestritten werden kann.

**Satzung** (von der Mitgliederversammlung zu beschließen, § 58 Nr. 4 BGB):

> Der Verein kann Mitgliedern, die dem zugestimmt haben, Mitteilungen und Einladungen auch zur Mitgliederversammlung in Textform über das Mitgliederportal zustellen. Ein Dokument gilt als zugegangen, sobald es im Postfach des Mitglieds abrufbar ist und das Mitglied darauf hingewiesen wurde. Die Zustimmung kann jederzeit widerrufen werden.

**Einwilligung auf Papier** (für Mitglieder ohne Portal-Zugang oder als Beleg; der Vorstand trägt sie danach ein):

> Ich bin damit einverstanden, dass mir der Verein Mitteilungen, Bescheide und Einladungen, auch zur Mitgliederversammlung, über mein Postfach im Mitgliederportal zustellt. Ein Dokument gilt als zugegangen, sobald es dort abrufbar ist und ich darauf hingewiesen wurde. Ich kann diese Einwilligung jederzeit im Portal oder gegenüber dem Vorstand widerrufen; danach erhalte ich die Dokumente wieder per Post.
>
> Name, Mitgliedsnummer, Ort, Datum, Unterschrift

Hinweis: Diese Einwilligung ist keine Einwilligung im Sinne der DSGVO. Sie legt nur fest, auf welchem Weg zugestellt wird; die Verarbeitung beruht auf der Mitgliedschaft (Art. 6 Abs. 1 lit. b DSGVO).

**Fristen:** Solange es keinen Hinweis per E-Mail gibt, sieht ein Mitglied den Hinweis erst, wenn es sich anmeldet. Deshalb geht ein Dokument, das nach 7 Tagen nicht geöffnet ist, zusätzlich per Post. Bei Fristen wie der Einladung zur Mitgliederversammlung entsprechend früher zustellen.
