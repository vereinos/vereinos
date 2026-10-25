# Postfach mit Zustellnachweis

Der Verein muss Mitgliedern rechtlich wichtige Dokumente zustellen – die Einladung zur Mitgliederversammlung, einen Beitragsbescheid, eine Kündigungsbestätigung – und später beweisen können, **was wann wem** zugestellt wurde. Dafür hat der Kern ein Postfach: Module legen ein PDF unveränderbar im Postfach der Mitglieder ab, und der Kern protokolliert manipulationssicher „zugestellt“, „Hinweis versandt“ und „geöffnet“. Wer keine digitale Zustellung hat, kommt nachweisbar auf die **Druckliste** des Vorstands. So bleibt niemand unbemerkt ohne das Dokument.

Vorbild ist das elektronische Postfach im Online-Banking: Laut EuGH (C-375/15, BAWAG) gilt eine Ablage im Portal nur dann als übermittelt, wenn der Absender aktiv darauf hinweist. Daraus folgen der eigene Schritt „Hinweis versandt“ und die Druckliste für ungeöffnete Dokumente.

> **Stand für den Vorstand:** Das Postfach hat eine eigene Seite in der Verwaltung (**Verwaltung → Postfach**, für alle mit dem Recht „Postfach verwalten“). Dort arbeitest du die **Druckliste** ab, siehst je Dokument das **Zustellprotokoll**, stellst selbst ein PDF zu und trägst auf der Seite des Mitglieds **Papier-Einwilligungen** ein (Schritt für Schritt unter [Für den Vorstand](#für-den-vorstand)). Wichtig bleibt:
>
> - Jemand im Vorstand muss die Druckliste **regelmäßig ansehen**, etwa einmal pro Woche und vor jeder Frist. Die Kachel „Postfach“ auf der Startseite der Verwaltung zeigt, wie viele Briefe offen sind. Sonst bleibt das Versprechen „niemand bleibt ohne Dokument“ auf dem Papier: Die Liste füllt sich, aber niemand verschickt die Briefe.
> - Eine Papier-Einwilligung gilt erst, wenn sie eingetragen ist. Bis dahin bekommt das Mitglied Post.

Datenschutz: [Verarbeitungsverzeichnis Postfach](datenschutz/postfach.md). Für Modul-Entwickler: [sdk/inbox.md](../sdk/inbox.md).

## Ablauf

1. Ein Modul mit dem Recht `core.inbox.deliver` schickt ein PDF an ein Mitglied (über dessen Konto) oder an alle aktiven Mitglieder.
2. Der Kern entscheidet **je Mitglied in derselben Transaktion** den Weg:
   - **digital**, wenn das Mitglied aktiv ist, ein Konto hat, das nicht gesperrt ist, und in die digitale Zustellung eingewilligt hat;
   - sonst **Post**: Das Dokument kommt sofort auf die Druckliste, mit Grund `no_account` (kein oder ein gesperrtes Konto) oder `no_consent` (keine Einwilligung).
3. Für jede digitale Zustellung schickt der Kern einen **Hinweis** als Benachrichtigung („Neues Dokument im Postfach“, Quelle `core.inbox`). Die Benachrichtigung lässt sich nicht stummschalten. Sie geht über eine Outbox: Die Zeile entsteht im selben Commit wie die Zustellung, ein Hintergrundlauf sendet sie, schreibt „Hinweis versandt“ und löscht die Zeile. Fällt der Kern dazwischen aus, holt der nächste Start den Hinweis nach – genau einmal. Bei Fehlern wiederholt der Lauf mit wachsendem Abstand (1 Minute, dann doppelt so lang, höchstens 6 Stunden). Hat das Mitglied auf einem Gerät [Push](benachrichtigungen.md#push) eingeschaltet, kommt der Hinweis dort zusätzlich als aktiver Hinweis an, nur mit dem Titel „Neues Dokument im Postfach“, ohne den Titel des Dokuments. Fristen und Zugangsregeln ändert das nicht: Maßgeblich bleibt der Hinweis in VereinOS; ein Push, der nicht ankommt, ändert am Zugang nichts.
4. **Geöffnet** heißt: Das Konto des Mitglieds selbst hat die Datei vollständig heruntergeladen. Gezählt wird nur der erste Abruf. Abrufe durch den Vorstand zählen nicht.
5. Bleibt ein digitales Dokument `print_after_days` Tage (Standard 7, vom Modul 0–30 wählbar) ungeöffnet, kommt es **zusätzlich** auf die Druckliste (Grund `unopened`). Wird es vor dem Postversand doch noch geöffnet, ist der Posten nicht mehr offen. Posten ohne Einwilligung bleiben offen, bis der Vorstand den Postversand vermerkt.
6. Der Vorstand druckt die Liste, schickt die Briefe und vermerkt den **Postversand** je Posten. Danach ist der Posten nicht mehr offen.

Ein Mitglied ohne Einwilligung, aber mit Konto sieht seine Dokumente trotzdem im Portal; zugestellt wird ihm per Post.

## Für Mitglieder

- **Postfach** (`/postfach`, Navigationspunkt „Postfach“): die Dokumente, neueste zuerst, mit „Herunterladen“ und je Dokument einem kleinen Protokoll (zugestellt, Hinweis versandt, geöffnet). Ungeöffnete tragen „Neu“. Der Link aus dem Hinweis (`/postfach/<id>`) öffnet das Dokument mit seinem Protokoll.
- **Zähler** in der oberen Leiste (Postfach-Symbol) und Abschnitt **Neu** des Schreibtischs: die ungeöffneten Dokumente.
- **Einwilligungs-Assistent:** Solange keine Einwilligung vorliegt, steht er oben im Postfach. Er erklärt: „Dokumente des Vereins gelten als zugestellt, wenn sie hier liegen und du darauf hingewiesen wurdest. Den Hinweis bekommst du als Benachrichtigung hier im Portal (die Glocke oben), nicht per E-Mail. Schau deshalb regelmäßig ins Portal. Öffnest du ein Dokument nicht, schickt der Verein es dir in der Regel nach 7 Tagen zusätzlich per Post.“ (Die 7 Tage sind die Voreinstellung; ein Modul kann für ein Dokument 0 bis 30 Tage wählen.) Knöpfe:
  - **Einwilligen** – ab jetzt digitale Zustellung.
  - **Später** – der Schreibtisch erinnert unter „Offene Assistenten“ daran.
  - **Jetzt nicht** – kein Hinweis mehr. Jederzeit wieder startbar im Menü (Profil → „Digitale Zustellung“) oder im Postfach mit „Digitale Zustellung einrichten“.
- Nach **Später** zeigt das Postfach „Noch nicht eingerichtet“. Konten ohne Mitglied sehen unter „Digitale Zustellung“ nur eine kurze Erklärung, dass es die digitale Zustellung für Mitglieder gibt.
- **Widerruf** im Postfach unter „Digitale Zustellung“ (mit Rückfrage). Danach kommt wieder Post. Bereits zugestellte Dokumente bleiben zugestellt.

Ausgetretene sehen ihr Postfach nicht mehr, weil ihr Konto gesperrt ist. Auskunft (Art. 15 DSGVO) bekommen sie über den Vorstand.

## Für den Vorstand

Alles Folgende steht in der Verwaltung unter **Postfach** (Kachel auf der Startseite der Verwaltung, Adresse `/verwaltung/postfach`). Dafür brauchst du das Recht „Postfach verwalten“ (standardmäßig hat es die Rolle „admin“, siehe [Rollen](rollen.md)). Das System prüft das Recht bei jedem Schritt selbst, nicht nur die Anzeige im Browser.

Die Seite **Postfach** zeigt oben den Knopf **Dokument zustellen**, darunter, wie viele Briefe auf der **Druckliste** warten, und darunter die **Dokumente** (neueste zuerst, höchstens 200) mit ihren Zahlen: Empfänger, digital, per Post, geöffnet und noch offene Briefe. Ein Tipp auf ein Dokument öffnet sein Zustellprotokoll.

### Druckliste abarbeiten

1. **Postfach → Druckliste öffnen.** Die offenen Posten stehen nach Dokument geordnet, je Posten mit Name und Grund (siehe Tabelle unten). Gelöschte Mitglieder erscheinen als „Gelöschtes Mitglied“. Anschriften kennt VereinOS noch nicht: Nimm sie aus eurer eigenen Adressliste.
2. Je Dokument **PDF zum Drucken herunterladen** und die Briefe drucken. Der Abruf wird im Prüfprotokoll vermerkt und zählt nicht als „geöffnet“.
3. Mit **Liste drucken** druckst du die Liste selbst: nur Name, Dokument und Grund, ohne Knöpfe und Navigation. So kannst du beim Eintüten abhaken.
4. Die Briefe verschicken.
5. Die verschickten Posten auswählen (oder **Alle auswählen**) und **Als per Post versandt markieren**. Eine Rückfrage nennt die Zahl der Briefe, denn das lässt sich nicht zurücknehmen: Die Posten verschwinden danach von der Druckliste. Nach dem Bestätigen werden die Posten nacheinander vermerkt. Klappt einer nicht, etwa weil er schon nicht mehr auf der Liste steht, steht die Meldung an diesem Posten; die anderen werden trotzdem vermerkt.

### Die Gründe auf der Druckliste

| Grund | Was er im Alltag heißt |
| --- | --- |
| Kein Konto | Das Mitglied hat kein Konto im Portal (oder sein Konto ist gesperrt). Es kann gar nichts digital bekommen, darum geht das Dokument immer per Post. |
| Keine Einwilligung | Das Mitglied hat ein Konto, aber nicht eingewilligt, Dokumente digital zu bekommen. Es sieht das Dokument zwar im Portal, zugestellt wird ihm aber per Post. Der Posten bleibt offen, bis der Postversand vermerkt ist, auch wenn das Mitglied das Dokument im Portal öffnet. |
| Nicht geöffnet | Das Mitglied hat eingewilligt, das Dokument aber nach der Frist (meist 7 Tage) noch nicht geöffnet. Es bekommt es zusätzlich per Post. Öffnet es das Dokument vorher doch noch, fällt der Posten weg. |

### Zustellprotokoll ansehen

**Postfach → ein Dokument antippen.** Oben stehen Titel, Datum der Zustellung, Absender („Vorstand“ oder das Modul), bis wann der Nachweis aufbewahrt wird, und eingeklappt die Prüfsumme (SHA-256) der Datei. Darunter steht je Empfänger der Weg (digital oder per Post mit Grund) und wann das Dokument **zugestellt**, der **Hinweis versandt**, es **geöffnet**, **auf die Druckliste gesetzt** und **per Post verschickt** wurde. Wo ein Schritt fehlt, steht „–“. Das Protokoll ist der Nachweis, etwa wenn ein Mitglied bestreitet, die Einladung bekommen zu haben, oder Auskunft verlangt.

### Dokument zustellen

Der Vorstand kann selbst ein PDF zustellen, an alle aktiven Mitglieder oder an ein einzelnes Mitglied. Absender ist dann „Vorstand“; im Postfach der Mitglieder steht „Vom Vorstand“.

1. **Postfach → Dokument zustellen** an alle aktiven Mitglieder. Für ein einzelnes Mitglied: **Mitglieder → das Mitglied öffnen → Dokument an dieses Mitglied zustellen**.
2. **PDF wählen.** Nur PDF, höchstens 10 MB; der Browser prüft das vorab.
3. **Titel und Art** (Einladung, Mitteilung, Bestätigung, Sonstiges). Den Titel sehen die Mitglieder im Postfach.
4. **Empfänger:** alle aktiven Mitglieder oder, wenn du von der Seite eines Mitglieds kommst, nur dieses (vorgewählt). Unter **Mehr Optionen** wählst du, wie lange der Nachweis aufbewahrt wird (3 Jahre Standard, 6 oder 10 Jahre nur für steuerlich oder handelsrechtlich aufzubewahrende Dokumente) und nach wie vielen Tagen ein ungeöffnetes Dokument per Post geht (Standard 7, 0 bis 30).
5. **Zusammenfassung:** Das System zählt vorab, wer das Dokument wie bekommt, z. B. „12 bekommen es digital, 5 per Post (3 ohne Konto, 2 ohne Einwilligung)“. Die Vorschau nennt nur Zahlen, keine Namen. Darunter steht: „Zugestellt ist zugestellt: Das Dokument lässt sich danach nicht mehr ändern.“ Klappt das Zählen nicht, gibt es **Erneut versuchen**; würde niemand das Dokument bekommen, führt **Zurück zu Empfänger** zurück.
6. **Jetzt zustellen.** Weil die Zustellung an viele Personen rechtlich wirksam ist, fragt das System nach einer frischen Bestätigung (Passkey oder Code), wenn die letzte länger her ist. Danach erscheint die Bestätigung mit dem Link zum Zustellprotokoll. Gehen Briefe per Post, stehen sie sofort auf der Druckliste, und ein Link führt direkt dorthin.

In jedem Schritt gibt es **Später** und **Jetzt nicht**:

- **Später** merkt Titel und Auswahl, solange dieser Browser-Tab offen ist; die PDF-Datei nicht. Auf der Seite **Postfach** steht dann **Entwurf fortsetzen**, dort wählst du die Datei noch einmal. Ein Entwurf für ein einzelnes Mitglied öffnet wieder für dieses Mitglied, nie für alle.
- **Jetzt nicht** verwirft deine Eingaben. Zugestellt wird in beiden Fällen nichts.

Ein Doppelklick oder ein erneuter Versuch nach einem Fehler stellt nichts doppelt zu. Jede Zustellung durch den Vorstand wird im Prüfprotokoll vermerkt, nur mit den Zahlen digital und per Post, ohne Titel und Namen.

### Papier-Einwilligung eintragen

1. **Mitglieder → das Mitglied öffnen.** Der Abschnitt **Digitale Zustellung** zeigt den Stand: ausgeschaltet (Dokumente kommen per Post) oder eingeschaltet, mit Datum und ob die Einwilligung **im Portal** oder **auf Papier** gegeben wurde.
2. Liegt der unterschriebene Bogen vor (siehe [Mustertexte](#mustertexte)): **Papier-Einwilligung eintragen** und die Rückfrage bestätigen. Danach steht dort „auf Papier seit …“. Digital bekommt das Mitglied Dokumente aber nur, wenn es auch ein Konto im Portal hat; ohne Konto kommt weiter Post (Grund „Kein Konto“ auf der Druckliste).
3. Widerruft ein Mitglied auf Papier: **Einwilligung widerrufen** und bestätigen. Danach kommt wieder Post; bereits zugestellte Dokumente bleiben zugestellt.

Eintragen geht nur für aktive Mitglieder. Beides wird im Prüfprotokoll vermerkt.

Ohne Oberfläche geht alles auch über die API, siehe [Ohne Oberfläche (API)](#ohne-oberfläche-api). Dort stehen auch die technischen Namen (Gründe `no_account`, `no_consent`, `unopened`, Quelle `core.board`, Prüfprotokoll-Aktionen `inbox.document_read`, `inbox.board_delivered`, `inbox.consent_set`).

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

**Was bedeutet das für den Vorstand?** Mit einer Prüfung lässt sich zeigen, dass der Zustellnachweis vollständig und unverändert ist: Kein Dokument, keine Datei und kein Eintrag „zugestellt“, „Hinweis versandt“ oder „geöffnet“ wurde nachträglich geändert, eingeschoben oder (außer durch die reguläre Bereinigung) gelöscht. Meldet die Prüfung `inbox intact`, ist alles in Ordnung. Meldet sie `inbox broken`, nichts löschen oder ändern und die Administration anrufen (siehe [Was tun bei Bruch?](#was-tun-bei-bruch)). Die Prüfung startet die Administration auf dem Server; die technischen Einzelheiten folgen hier.

Jedes Ereignis (`delivered`, `hint_sent`, `opened`, `print_listed`, `postal_sent`, `consent_given`, `consent_withdrawn`, `purge`) trägt einen HMAC-SHA256 über seinen Inhalt, den Hash des Dokuments und den Prüfwert seines Vorgängers; jede Dokumentzeile trägt einen eigenen. Der Schlüssel kommt per HKDF aus `core.key` (Info `vereinos inbox v1`) und liegt nicht in der Datenbank. Geprüft wird lokal auf dem Server, als Dienstbenutzer:

```
$ sudo -u vereinos vos-core inbox verify
inbox intact: 12 documents, 11 files, 3504 deliveries, 9871 events
```

Der Befehl prüft jede Dokumentzeile, jede PDF-Datei gegen ihren Hash, die Kette der Ereignisse und ob jede Zustellung zu ihren Ereignissen passt. Bei einem Bruch nennt er nur Stelle und Grund, nie Inhalte, und endet mit Exit-Code 3:

```
inbox broken at event 2001: mac_mismatch
Next: keep a copy of core.db, core.key and the directory inbox and change or delete nothing. See docs/postfach.md, section "Was tun bei Bruch?".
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

Exit-Codes, Benutzer und Hinweise zu Migrationen und Kopien wie bei `vos-core audit verify` (siehe [Prüfprotokoll prüfen](konfiguration.md#prüfprotokoll-prüfen)).

### Was tun bei Bruch?

Eine Kopie von `core.db`, `core.key` und dem Verzeichnis `inbox/` sichern und nichts ändern oder löschen, auch keine Sicherung zurückspielen. Dann den Vorstand informieren; er entscheidet über das weitere Vorgehen (etwa, ob betroffene Dokumente erneut per Post zugestellt werden).

**Verzeichnis `inbox/damaged/`:** Stellt ein Modul ein Dokument zu, dessen Inhalt schon gespeichert ist, prüft der Kern die vorhandene Datei. Passt sie nicht mehr zu ihrem Hash (sie wurde also verändert oder ist kaputt), löscht er sie nicht, sondern verschiebt sie schreibgeschützt nach `<data_dir>/inbox/damaged/<sha256>-<zeitstempel>.pdf` und legt die neue, richtige Datei an ihre Stelle. Im Log steht dann die Warnung `stored file does not match its hash, moved to damaged/` mit dem SHA-256 (ohne Titel oder Namen). Danach meldet `vos-core inbox verify` wieder `inbox intact`, weil der Inhalt wieder stimmt – die veränderte Datei ist aber die Spur, wie es dazu kam. Liegt dort eine Datei, ist das ein Bruch wie oben: das Verzeichnis mitsichern, den Vorstand informieren und klären lassen, wer oder was die Datei verändert hat. Weder die tägliche Bereinigung noch `inbox verify` fassen das Verzeichnis an; der Vorstand löscht die Dateien erst nach der Klärung von Hand, spätestens mit dem Fristende des Dokuments (sie enthalten den Inhalt des Dokuments).

**Grenzen:** Wer nur die neuesten Ereignisse löscht, fällt nicht auf. Wer den laufenden Server samt Datenordner übernimmt, kann die Kette neu berechnen.

## Mustertexte

Vor Gebrauch rechtlich prüfen lassen. Der Verein hat entschieden: Die Satzung erlaubt die elektronische Zustellung, und jedes Mitglied willigt zusätzlich selbst ein (im Portal oder auf Papier). Ohne Einwilligung kommt Post. Das ist rechtlich am sichersten, weil der Zugang sonst bestritten werden kann.

**Satzung** (von der Mitgliederversammlung zu beschließen, § 58 Nr. 4 BGB):

> Der Verein kann Mitgliedern, die dem zugestimmt haben, Mitteilungen und Einladungen, auch zur Mitgliederversammlung, in Textform über das Mitgliederportal zustellen. Ein Dokument gilt als zugegangen, sobald es im Postfach des Mitglieds abrufbar ist und der Verein das Mitglied darauf hingewiesen hat (etwa durch eine Benachrichtigung im Mitgliederportal). Die Zustimmung kann jederzeit widerrufen werden.

Zum Hinweis: Solange es keinen Hinweis per E-Mail gibt, ist der Hinweis eine Benachrichtigung im Portal (die Glocke oben und die Karte auf dem Schreibtisch). Das Mitglied sieht sie, wenn es sich anmeldet. Kommt später ein Hinweis per E-Mail dazu, passt der Satzungstext weiterhin; den Text der Einwilligung dann um „und per E-Mail“ ergänzen.

**Einwilligung auf Papier** (für Mitglieder mit Portal-Konto, die ihre Zustimmung lieber auf Papier geben, statt im Portal auf „Einwilligen“ zu klicken; der Vorstand trägt sie danach ein, siehe [Für den Vorstand](#für-den-vorstand)). Für Mitglieder ohne Portal-Konto ist der Bogen nicht gedacht: Sie können nichts digital empfangen und bekommen ihre Dokumente immer per Post (Grund `no_account`).

> Ich habe ein Konto im Mitgliederportal des Vereins und bin damit einverstanden, dass mir der Verein Mitteilungen, Bescheide und Einladungen, auch zur Mitgliederversammlung, über mein Postfach im Mitgliederportal zustellt. Ein Dokument gilt als zugegangen, sobald es dort abrufbar ist und der Verein mich darauf hingewiesen hat. Den Hinweis bekomme ich als Benachrichtigung im Mitgliederportal; ich sehe ihn, wenn ich mich dort anmelde. Öffne ich ein Dokument nicht, schickt mir der Verein es in der Regel nach 7 Tagen zusätzlich per Post. Ich kann diese Einwilligung jederzeit im Portal oder gegenüber dem Vorstand widerrufen; danach erhalte ich die Dokumente wieder per Post.
>
> Name, Mitgliedsnummer (falls vorhanden) oder Anschrift, Ort, Datum, Unterschrift

Hinweis: Diese Einwilligung ist keine Einwilligung im Sinne der DSGVO. Sie legt nur fest, auf welchem Weg zugestellt wird; die Verarbeitung beruht auf der Mitgliedschaft (Art. 6 Abs. 1 lit. b DSGVO).

**Fristen:** Solange es keinen Hinweis per E-Mail gibt, sieht ein Mitglied den Hinweis erst, wenn es sich anmeldet. Deshalb geht ein Dokument, das nach 7 Tagen nicht geöffnet ist, zusätzlich per Post. Bei Fristen wie der Einladung zur Mitgliederversammlung entsprechend früher zustellen.

## Ohne Oberfläche (API)

Alles aus der Verwaltung geht auch über die API, etwa für Skripte, am einfachsten mit `curl` und der Sitzung der Kommandozeile `vos`. Die Aufrufe brauchen das Recht `core.inbox.manage`.

### Beispielaufrufe

Einmal anmelden (siehe [Kommandozeile](cli.md#anmelden)), dann liegt das Token in der Sitzungsdatei von `vos`:

```sh
vos login --url https://verein.example
TOKEN=$(jq -r .token ~/.config/vereinos/session.json)   # macOS: ~/Library/Application Support/vereinos/session.json
VEREIN=https://verein.example
```

Druckliste abrufen (offene Posten mit Name, Dokument und Grund, älteste zuerst):

```sh
curl -s -H "Authorization: Bearer $TOKEN" "$VEREIN/api/v1/inbox/admin/print-list" \
  | jq -r '.items[] | [.id, .familyName, .givenName, .title.de, .reason] | @tsv'
```

Nach dem Verschicken des Briefs den Postversand vermerken (die erste Spalte ist die ID des Postens):

```sh
curl -s -X POST -H "Authorization: Bearer $TOKEN" "$VEREIN/api/v1/inbox/admin/deliveries/<posten-id>/postal"
```

Eine Papier-Einwilligung eintragen (die Mitglieds-ID zeigt `vos members list`); mit `false` statt `true` einen Widerruf auf Papier:

```sh
curl -s -X PUT -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"given": true}' "$VEREIN/api/v1/inbox/admin/members/<mitglieds-id>/consent"
```

Alle Aufrufe:

| Aufruf | Wirkung |
| --- | --- |
| `GET /api/v1/inbox/admin/print-list` | offene Druckposten, älteste zuerst: Name des Mitglieds, Dokument, Grund `no_consent`, `no_account` oder `unopened`. Setzt vorher fällige ungeöffnete Zustellungen auf die Liste. |
| `POST /api/v1/inbox/admin/deliveries/{id}/postal` | Postversand vermerken (`postal_sent`). Ein zweiter Aufruf ändert nichts; `409 not_listed`, wenn der Posten nicht auf der Liste steht. |
| `GET /api/v1/inbox/admin/documents/{id}/protocol` | Dokument (Hash, Größe, Frist) mit allen Zustellungen: wer, welcher Weg, wann zugestellt, Hinweis, geöffnet, gedruckt, per Post. |
| `GET /api/v1/inbox/admin/documents/{id}/file` | das PDF. Zählt nicht als geöffnet, steht als `inbox.document_read` im Prüfprotokoll. |
| `PUT /api/v1/inbox/admin/members/{id}/consent` mit `{"given": true\|false}` | Einwilligung vom Papierformular erfassen oder widerrufen (`inbox.consent_set` im Prüfprotokoll). Erteilen nur für aktive Mitglieder. |
| `GET /api/v1/inbox/admin/members/{id}/consent` | Stand der Einwilligung: `{"given", "since"?, "by"?: "self"\|"admin"}`; `404` für ein unbekanntes Mitglied. |
| `GET /api/v1/inbox/admin/documents` | die neuesten 200 Dokumente: `{"items": [{"id", "source", "kind", "title", "createdAt", "recipients", "digital", "print", "opened", "postalOpen"}]}`. Setzt vorher fällige ungeöffnete Zustellungen auf die Druckliste. |
| `POST /api/v1/inbox/admin/recipients` mit `{"members": "active"}` oder `{"member": "<id>"}` | Vorschau vor dem Zustellen, nur Zahlen: `{"digital", "noAccount", "noConsent"}`. Ausgetretene zählen nicht. |
| `POST /api/v1/inbox/admin/documents` | ein PDF zustellen, Absender `core.board`. Multipart wie bei [Modulen](../sdk/inbox.md) (`meta`, dann `file`, gleiche Grenzen und Fehlercodes). In `meta`: `to` wie bei der Vorschau, `kind` (`invitation`, `notice`, `confirmation` oder `other`), `title` (`{"de": "…"}`, ein Text in der Sprache der Oberfläche), `filename`, `key` (eine UUID je Durchlauf), `retain_years` (3, 6 oder 10, Standard 3), `print_after_days` (0–30, Standard 7). Braucht eine frisch bestätigte Sitzung (sonst `403 reauth_required`). Antwort `201 {"id", "digital", "print"}`; derselbe `key` mit derselben Datei liefert dieselbe ID, mit anderer Datei `409 key_conflict`; `409 no_recipients`, wenn das Dokument niemanden erreichen würde. Steht als `inbox.board_delivered` im Prüfprotokoll. |

Postversand, Einwilligung und Zustellungen des Vorstands stehen außerdem im Prüfprotokoll (`inbox.postal_sent`, `inbox.consent_set`, `inbox.board_delivered`).
