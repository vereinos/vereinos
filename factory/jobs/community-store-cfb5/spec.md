# Offener Store, Stufe 1: Anbieter im Browser abonnieren, Katalog täglich abrufen

## Ziel
Ein Vereinsvorstand will Module eines anderen Anbieters nutzen. Heute muss er dafür Schlüssel in `/etc/vereinos/allowed_signers` schreiben und Kataloge per Befehl einspielen. Danach trägt die Administration einen Anbieter (Kurzname, Katalog-Adresse, Schlüssel) ganz im Browser ein. Der Kern holt dessen Katalog täglich, und die Module erscheinen unter **Hinzufügen** mit dem Hinweis „Nicht von VereinOS“. Eine zentrale Stelle, die Anbieter freigibt, gibt es bewusst nicht (Entscheidung des Maintainers vom 2026-12-07).

## Umfang
**Supervisor** (`core/internal/supervisor`), Rechte und Grenzen wie bei den übrigen Socket-Endpunkten:
- `POST /v1/publishers` `{publisher, key}` (≤ 2 KiB, unbekannte Felder `400`): Kurzname wie `validPublisher` (nie `vereinos…`), `key` genau eine Zeile `ssh-ed25519 <base64>`. Höchstens 20 Anbieter. Gespeichert als `<dir>/publishers/<p>.json` (Ordner `0700`, Datei `0600`, atomar). Steht `<p>` schon im Supervisor-Zustand oder in `/etc/vereinos/allowed_signers`: `409 publisher_exists`.
- `GET /v1/publishers`: alle Anbieter mit `source` (`browser` | `server`), Fingerabdruck und `issued` des gültigen Katalogs.
- `DELETE /v1/publishers/{p}`: entfernt Schlüssel und `<dir>/catalogs/<p>/`. Ein Anbieter mit `source: server` ergibt `409 server_managed`.
- `POST /v1/catalogs/{p}` (Katalog + Signatur, ≤ 1 MiB + 8 KiB): dieselben Prüfungen wie `catalog import`, auch der Schutz gegen Zurückspielen je Anbieter und die 24-Stunden-Grenze. `publisher` muss `<p>` sein, `vereinos` wird abgelehnt. Fehlercodes `invalid_signature`, `invalid_catalog`, `not_newer`. Bei jedem Fehler bleibt alles unverändert.
- Signaturprüfung für Dritte: Vertrauensanker sind `/etc/vereinos/allowed_signers` (Expertenweg, bleibt) **und** `<dir>/publishers/`, jeweils mit Hauptperson genau `<p>` und Namensraum `vereinos-catalog-<p>`. Vorrang, `publisher_differs` und die Herausgeber-Markierung bleiben unverändert. Der Katalog von VereinOS bleibt beim Handimport.

**Kern** (Recht `core.modules.manage`):
- Migration `0054_module_publishers.sql`: `module_publishers` (`publisher` PK, `url`, `fingerprint`, `created_at`, `last_fetch_at`, `last_fetch_result`). Den Schlüssel selbst hält nur der Supervisor.
- `GET /api/v1/modules/publishers`: Abos zusammengeführt mit `GET /v1/publishers`, dazu der letzte Abruf und die Zahl der installierten Module je Anbieter.
- `POST /api/v1/modules/publishers` `{publisher, url, key}`: frische Bestätigung (`403 reauth_required`), nie aus einem Web-Terminal (`403 not_in_terminal`). `url` nur `https://`, ohne Benutzerdaten, ≤ 512 Zeichen. Reihenfolge: Prüfprotokoll `module.publisher_added` (Ziel `publisher/<p>`, Detail Fingerabdruck und Host), dann Supervisor, dann Zeile, dann eine Benachrichtigung an alle Konten mit `core.modules.manage` (Paket `notify`), dann sofort der erste Abruf.
- `DELETE /api/v1/modules/publishers/{p}`: frische Bestätigung, Prüfprotokoll `module.publisher_removed`, Supervisor `DELETE`, Zeile löschen, Benachrichtigung wie oben.
- Abruf: einmal täglich (Startzeit mit Zufallsversatz) und direkt nach dem Hinzufügen. Geholt werden `<url>` und `<url>.sig` und dann an `POST /v1/catalogs/{p}` weitergereicht.
  - Verbindung: `net/http` mit 30 s Zeitlimit, höchstens 3 Weiterleitungen, nur auf `https`. Ziele auf Loopback und Link-Local werden abgelehnt.
  - Anfrage: neutrale Kennung `VereinOS-Katalog/1` ohne Vereinsnamen und Version, keine Cookies.
  - Ergebnis: Gespeichert wird nur ein Code (`ok`, `unchanged` bei `not_newer`, `unreachable`, `too_large`, `invalid_signature`, `invalid_catalog`). Inhalte kommen nie ins Log und nie in die Oberfläche.
- Verarbeitungsverzeichnis (`core/internal/ropa`): Eintrag „Abruf von Modulkatalogen“, solange mindestens ein Abo besteht. Empfänger ist der Anbieter. Er erhält die IP-Adresse des Servers und den Zeitpunkt, keine Mitgliederdaten.

**Oberfläche** (`web/app`): neuer Reiter „Anbieter“ unter *Verwaltung → Module*.
- Liste je Anbieter: Kurzname, Adresse, Fingerabdruck, letzter Abruf, Zahl der Module. Anbieter mit `source: server` stehen dort mit „Auf dem Server eingetragen“ und ohne Löschknopf.
- Assistent „Anbieter hinzufügen“ und Dialog „Abo beenden“ (siehe Bedienung).

**Doku** (gehört zum Job): `docs/architektur.md` (Einleitung „nicht über fremde Repositories nachgeladen“, Abschnitt 8), `docs/supervisor-schnittstelle.md` (Kataloge Dritter: neuer Weg, Endpunkte, neues Restrisiko), `docs/installation.md` (Neue Modul-Versionen ohne neues Paket), `docs/hilfe/{de,en}/module-anbieter.md`, Verarbeitungsverzeichnis in `docs/datenschutz/`.

Migration: 0054.

## Nicht im Umfang
- Filter nach Herkunft auf der Modulseite und Anleitung für Anbieter (Stufe 2).
- Abruf des VereinOS-Katalogs übers Netz, Katalog-Format 2 (K2), neue Manifest-Felder.
- Änderungen an Zustimmungsdialog, Modul-Isolation oder Vorrang.
- Die Lücken beim Rückweg, siehe „Später“.

## Akzeptanzkriterien
1. `POST /v1/publishers`: Tabellentest mit gültigem Eintrag (Datei `0600` in `0700`) und den Fehlerfällen: Name `vereinos`/`vereinos-x`, Muster verletzt, anderer Schlüsseltyp, zwei Schlüssel, unbekanntes Feld, 21. Anbieter, schon vorhanden (auch in `/etc`). Jeder Fehler lässt den Zustand unverändert.
2. Ein im Browser eingetragener Schlüssel verifiziert nie einen Katalog mit `publisher: vereinos` oder unter den Namensräumen `vereinos-catalog`/`vereinos-release`. Ein Katalog von `<p>` mit der ID `imkerei` überschreibt das Modul von VereinOS nicht. Die bestehenden Tests zum Vorrang bleiben grün.
3. `POST /v1/catalogs/{p}`: Ein gültiger Katalog wird übernommen. Gleiches oder älteres `issued` ergibt `not_newer`, falsche Signatur `invalid_signature`; in beiden Fällen ändert sich nichts. Ein Katalog über der Größengrenze ergibt `413`.
4. `DELETE /v1/publishers/{p}`: Danach fehlen die Einträge von `<p>` in `GET /v1/catalog`. Ein installiertes Modul von `<p>` läuft weiter, hat `update_available: false` und lässt sich mit `remove` entfernen. Ein Anbieter mit `source: server` ergibt `409`.
5. `POST /api/v1/modules/publishers`: Ohne frische Bestätigung `403`, aus einem Web-Terminal `403`, bei ungültigen Angaben `400`. Im Erfolgsfall steht der Eintrag im Prüfprotokoll vor dem Supervisor-Aufruf, und jedes Konto mit `core.modules.manage` bekommt eine Benachrichtigung (Test mit Fake-Supervisor).
6. `DELETE /api/v1/modules/publishers/{p}`: frische Bestätigung nötig, Prüfprotokoll und Benachrichtigung, die Zeile ist weg.
7. Abruf (Test mit `httptest.NewTLSServer`):
   - `http://`, Loopback, eine Weiterleitung auf `http` oder > 1 MiB führen zum passenden Ergebnis-Code ohne Aufruf an den Supervisor.
   - Die Kennung ist `VereinOS-Katalog/1`, Cookies werden nicht gesendet.
   - Zeitplan: ein Lauf je Tag und einer direkt nach dem Hinzufügen.
8. Ende zu Ende (Kern gegen echten Supervisor im Testordner): Anbieter hinzufügen → Abruf → `GET /api/v1/modules/catalog` liefert das Modul mit `publisher: <p>`. Die Installation über die bestehende API mit `publisher` gelingt.
9. Das Verarbeitungsverzeichnis enthält „Abruf von Modulkatalogen“ genau dann, wenn mindestens ein Abo besteht.
10. Assistent und Liste wie unter „Bedienung“. vitest deckt ab: „Später“, „Jetzt nicht“, Passkey-Schritt, Fehlertexte je Code, Dialog „Abo beenden“ mit Link zu „Entfernen“.
11. Alle Texte über i18n (de, en). `./scripts/browsercheck` für den Reiter Anbieter bleibt ohne Befund (360 px/Desktop, hell/dunkel, CSP, axe).
12. Die Doku aus dem Umfang beschreibt die neue Regel und das Restrisiko, die alte Regel „ein übernommener Kern kann keinen Anbieter hinzufügen“ steht nirgends mehr. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Bewusst aufgegeben:** Ein übernommener Kern (oder wer den Zustandsordner des Supervisors beschreiben kann) kann einen Anbieter hinzufügen und dessen Module installieren lassen. Ausgeglichen wird das so:
  - frische Bestätigung mit Passkey, Prüfprotokoll und Benachrichtigung aller Admins;
  - Kennzeichnung „Nicht von VereinOS“, unveränderter Zustimmungsdialog und unveränderte Container-Härtung;
  - ein Anbieter kann nie für VereinOS signieren oder Module von VereinOS überschreiben. Pins kommen weiter nur aus signierten Katalogen.
- **Rückweg und Entfernen (geprüft):**
  - „Entfernen“ (mit oder ohne Daten) geht für jedes Modul in der Oberfläche, unabhängig vom Anbieter und auch nach dem Ende eines Abos. Der Auftrag `remove` braucht nur die ID.
  - Scheitert ein Update, setzt der Supervisor das Modul automatisch auf die vorige Version zurück, auch mit Daten.
  - **Es fehlt:** (a) Ein *gelungenes* Update lässt sich nicht zurücknehmen, weder in der Oberfläche noch per Befehl (der Supervisor geht nie auf eine ältere Version zurück). (b) Ein abgebrochenes Update setzt nur der Befehl `vos-supervisor update <id> --rollback` am Server fort, die Oberfläche verweist dafür auf die Person, die den Server betreut.
- Personenbezogene Daten: keine von Mitgliedern. Der Anbieter sieht die IP-Adresse des Servers und die Uhrzeit, deshalb gibt es den Eintrag im Verzeichnis und einen Hinweis im Assistenten. Im Kern liegen nur Kurzname, Adresse, Fingerabdruck und das letzte Abrufergebnis, gelöscht mit dem Abo.
- Modulgrenzen: Module sehen Abos und Kataloge nicht.

## Bedienung
Assistent „Anbieter hinzufügen“ mit drei Schritten; „Später“ und „Jetzt nicht“ gibt es in jedem Schritt:
1. **Erklärung in einfachen Worten:** Module eines Anbieters sind fremde Programme. VereinOS prüft den Anbieter nicht. Sie bekommen nur die Rechte, denen du zustimmst, und lassen sich jederzeit entfernen. Der Anbieter sieht die Adresse eures Servers, wenn VereinOS den Katalog abruft.
2. **Angaben:** Kurzname, Adresse und Schlüssel. Der Fingerabdruck erscheint in Vierergruppen mit dem Satz „Wenn der Anbieter dir einen Fingerabdruck genannt hat, vergleiche ihn“. Das ist keine Pflicht.
3. **Hinzufügen** mit Passkey. Danach zeigt der Assistent das Ergebnis des ersten Abrufs und einen Link zu **Hinzufügen**.

„Abo beenden“ fragt nach, nennt die installierten Module des Anbieters („laufen weiter, bekommen keine Updates mehr“) und verlinkt **Entfernen**.

## Vorbild
- Home Assistant „Add-on-Repositories hinzufügen“: Adresse in der Oberfläche eintragen, keine zentrale Freigabe.
- F-Droid: Paketquelle als Paar aus Adresse und Fingerabdruck.
- APT `signed-by`: ein Schlüssel je Quelle, nur für diese Quelle gültig.

## Später
- **Stufe 2:** Filter „Von VereinOS“ bzw. nach Anbieter auf der Modulseite und Anleitung für Anbieter (Katalog signieren, unter https veröffentlichen, Schlüssel und Fingerabdruck weitergeben). Den Herausgeber zeigt die Detailseite schon (`module-detail.tsx`).
- **Stufe 3 (eigener Job, vor dem nächsten Release empfohlen):**
  - „Zur vorigen Version zurück“ in der Oberfläche: altes Image per Digest und das Backup vor dem Update behalten, Rückkehr mit Zustimmung und Passkey;
  - ein abgebrochenes Update aus der Oberfläche fortsetzen (heute nur `update --rollback`).
- Abruf auch für den Katalog von VereinOS. Hinweis auf der Startseite, wenn der Abruf eines Anbieters seit mehreren Tagen scheitert.
