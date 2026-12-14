# Beiträge V3b: kein stiller neuer core.key

## Ziel
Heute legt `vos-core` beim Start still einen neuen `core.key` an, sobald die Datei fehlt, auch wenn `core.db` schon da ist. Damit sind ohne Warnung die Modul-Datenschlüssel (V3a, z. B. IBANs im Beitragsmodul), TOTP, die Kette des Prüfprotokolls, die OIDC-Signatur und die paarweisen `sub` aller Module unbrauchbar. Danach verweigert der Kern den Start mit einem klaren Hinweis auf das Backup. Einen neuen Schlüssel gibt es dann nur noch mit dem ausdrücklichen `--new-core-key`, und `docs/backup.md` beschreibt, welche Daten dabei verloren gehen und wie man `core.key` zurückholt (Konzept Beiträge, Abschnitt 9, „Wechsel oder Verlust von `core.key`“, Punkt c).

## Umfang
- **Regel (Annahme, bewusst weiter als „Module mit Daten“):** Fehlt `<data_dir>/core.key` und gibt es `<data_dir>/core.db`, legt der Kern keinen Schlüssel an. Vor dem Laden des Schlüssels öffnet der Kern weder `core.db` noch fragt er den Supervisor, er kann also nicht zuverlässig wissen, ob Module mit Daten installiert sind. Eine `core.db` ohne `core.key` entsteht im normalen Betrieb nie, weil `LoadKey` vor dem Öffnen der Datenbank läuft. Ein neuer Schlüssel zerstört auch ohne Module TOTP, Prüfprotokoll und Anmeldung bei Modulen. Für den Erststart (kein `core.db`) ändert sich nichts.
- `core/internal/auth/keys.go`:
  - `LoadKey` liefert in diesem Fall einen eigenen Fehler (z. B. `ErrKeyMissingWithData`, als `*KeyError` oder daneben), statt einen Schlüssel anzulegen.
  - Neue Funktion `CreateKey(dataDir)`: legt `core.key` an wie bisher `LoadKey` (`O_EXCL`, `0600`, `Sync`). Gibt es die Datei schon, ändert sie nichts und meldet einen Fehler. Den Schreibweg teilt sie mit `LoadKey`.
- `core/cmd/vos-core/main.go`:
  - **Start ohne Argumente:** Bei dem neuen Fehler gibt der Kern auf stderr einen Hinweis aus und endet mit Exit-Code 2. Der Hinweis enthält Pfad, „core.key aus dem Kern-Backup zurückholen“, den Verweis `docs/backup.md` (Abschnitt „core.key verloren“) und als letzten Ausweg `vos-core --new-core-key` samt Warnung vor Datenverlust. systemd startet dann wegen `RestartPreventExitStatus=2` nicht endlos neu.
  - **Neuer Einmal-Befehl `vos-core --new-core-key`** (Einzelargument in `dispatch`, startet keinen Server). Er liest die Konfiguration wie `recover`, prüft wie `recover`, dass er als Besitzer von `data_dir` bzw. `core.db` läuft (sonst Exit-Code 2 mit passendem `sudo -u`), und nimmt die Sperre `core.lock` (läuft der Kern: Exit-Code 1 „stop vos-core first“). Dann ruft er `CreateKey` auf.
  - **Ausgabe:** Auf stderr steht eine Warnung mit der Liste der Folgen (wie in der Doku) und den nächsten Schritten (`systemctl start vereinos`, TOTP neu einrichten, Module mit `data_key` neu installieren oder Daten neu erfassen). Exit-Code 0. Gibt es `core.key` schon: Exit-Code 2 „core.key exists; nothing changed (there is no rotation)“.
  - `coreUsage` nennt den Befehl.
- **Doku:**
  - `docs/backup.md` bekommt einen neuen Abschnitt „core.key verloren oder ersetzt“ mit vier Teilen:
    - Datenverlust: verschlüsselte Felder in Modulen mit `data_key` unlesbar (z. B. IBAN), SEPA-Mandate neu erfassen, Belege unter alten Pseudonymen nicht mehr zuordenbar, TOTP neu einrichten, Prüfprotokoll-Kette ab hier gebrochen, neue OIDC-Signatur und neue paarweise `sub` (Module sehen neue Konten), Client-Secrets externer Anbieter neu setzen. Ein Update eines Moduls mit `data_key` endet mit `data_key_changed`.
    - Wiederherstellung: (a) ganzes Kern-Backup mit `vos-core backup restore --replace`. (b) Nur den Schlüssel aus dem neuesten Kern-Backup holen: vorher `vos-core backup verify`, dann `age -d … | tar x core.key`, `install -m 600 -o vereinos` nach `data_dir`.
    - Warnung: Ein `--new-core-key` lässt sich durch Zurückholen des alten Schlüssels nicht rückgängig machen, ohne das inzwischen Neue (neu eingerichtetes TOTP usw.) erneut zu verlieren.
    - VM- und Volume-Schnappschüsse am Supervisor vorbei setzen keine Restore-Markierung (`restored_at`). Nach dem Zurückspielen eines solchen Schnappschusses muss man von Hand gegen den Kontoauszug prüfen.
  - Kurz angepasst: `docs/konfiguration.md` („core.key und Backup“: der Kern erzeugt nur beim Erststart einen Schlüssel), `docs/cli.md` (Befehl, Exit-Codes), `sdk/datenschluessel.md` („Was nicht abgedeckt ist“: Verweis auf den neuen Abschnitt).
- Keine Migration, keine neue Abhängigkeit, keine Änderung an Supervisor, Paket oder systemd-Units.

## Nicht im Umfang
- Rotation von `core.key` (eigener späterer Kern-Job, Konzept Abschnitt 10).
- Erkennen, dass Module Daten haben, wenn `data_dir` des Kerns ganz fehlt (Erststart-Fall). Diesen Fall fängt der Supervisor schon mit `data_key_changed` ab (V3a). Die Doku nennt die Reihenfolge: Kern-Backup zurückspielen, bevor der Kern startet.
- `key_check`, `409 key_changed`, `pseudonyms_unresolved` im Beitragsmodul (Konzept Punkte a, b, gehören zu V1/V2).
- Eintrag ins Prüfprotokoll beim Anlegen per `--new-core-key`.
- Restore nur des Schlüssels als eigener Befehl.

## Akzeptanzkriterien
1. Test `auth`: leeres `data_dir` → `LoadKey` legt `core.key` (`0600`, 32 Byte) an wie bisher.
2. Test `auth`: `core.db` vorhanden, `core.key` fehlt → `LoadKey` liefert den neuen Fehler (`errors.Is`/`errors.As`), und danach gibt es keine `core.key`.
3. Test `auth`: `core.key` vorhanden (mit und ohne `core.db`) → `LoadKey` liest ihn unverändert. Eine falsche Größe bzw. falsche Rechte geben weiter `*KeyError`.
4. Test `auth`: `CreateKey` legt bei fehlender Datei an, bei vorhandener Datei ändert es nichts (Inhalt bytegleich) und meldet einen Fehler.
5. Test `vos-core` (tabellengetrieben über `dispatch` bzw. die Startfunktion): Start mit `core.db` ohne `core.key` → Exit-Code 2. stderr enthält `--new-core-key` und `docs/backup.md` und keinen Schlüsselinhalt. Es wird kein Server gestartet.
6. Test: `vos-core --new-core-key` mit `core.db` ohne `core.key` → Exit-Code 0, `core.key` existiert, stderr nennt die Folgen. Ein anschließender normaler Start lädt den Schlüssel.
7. Test: `vos-core --new-core-key` bei vorhandenem `core.key` → Exit-Code 2, Datei bytegleich.
8. Test: `vos-core --new-core-key` bei gehaltener Sperre `core.lock` → Exit-Code 1, keine Datei angelegt. Als falscher Benutzer (über `euid` in `recoverEnv`) → Exit-Code 2.
9. `vos-core help` nennt `--new-core-key`.
10. `docs/backup.md` enthält den Abschnitt mit allen vier Teilen aus „Umfang“. `docs/konfiguration.md`, `docs/cli.md` und `sdk/datenschluessel.md` sind angepasst.
11. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Der Schlüssel erscheint nie in Ausgabe, Log oder Fehlertext, nur sein Pfad.
- Fail-safe: Im Zweifel (`core.db` da) startet der Kern nicht, statt Daten still unlesbar zu machen.
- `--new-core-key` nur als Besitzer von `data_dir` und nur bei angehaltenem Kern (`core.lock`). Er überschreibt nie einen vorhandenen Schlüssel.
- Keine personenbezogenen Daten berührt. Modulgrenze unverändert: Der Supervisor sieht `core.key` weiterhin nie.
- Die Doku sagt ehrlich, dass Schnappschüsse am Supervisor vorbei nicht erkannt werden.

## Bedienung
Keine Oberfläche. Die Texte auf stderr sind wie bei den anderen Kern-Befehlen englisch, die Doku ist deutsch.

## Später
- Prüfprotokoll-Eintrag `core.key_created` beim Anlegen per `--new-core-key`.
- `vos-core backup restore --key-only` (nur `core.key` aus einem geprüften Backup zurückholen).
- Kern-Job „`core.key` rotieren“ (Konzept Abschnitt 10).
