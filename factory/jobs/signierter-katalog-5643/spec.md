# Signierter Modul-Katalog (Betrieb #20b-i)

## Ziel
Neue Modul-Versionen kommen bisher nur mit einem neuen `.deb` auf den Server, weil allein der Paket-Katalog (`image.json`) Version und Digest festlegt. Der Maintainer kann künftig einen eigenen, mit `ssh-keygen -Y sign` signierten Katalog (Modul-ID, Version, Image-Digest, Manifest) herausgeben. Der Supervisor prüft ihn in Go und bietet dessen Module für `install`, `update` und Transport an, ohne neues Paket. Zustimmung und Oberfläche folgen in 20b-ii.

## Umfang
- **Format** `vereinos-catalog.json` (höchstens 1 MiB, strikt geparst, unbekannte Felder → ungültig) und daneben `vereinos-catalog.json.sig` (Armor `SSH SIGNATURE`):
  `{"format":1,"publisher":"vereinos","issued":"<RFC 3339 UTC>","modules":[{"id","version","digest":"sha256:<64 hex>","manifest":{…module.json…}}]}`.
  Annahme: Das Manifest steht mit drin. Ohne es kann der Supervisor weder Rechte vergleichen noch Compose bauen, und es ist so von derselben Signatur gedeckt. Je ID höchstens ein Eintrag, höchstens 200 Einträge. Jedes Manifest muss `manifest.Parse` bestehen und dieselbe `id`/`version` wie sein Eintrag haben, sonst ist der **ganze** Katalog ungültig.
- **Prüfung in Go** `core/internal/supervisor/sshsig.go` (neu): SSHSIG-Format (Magic, Version 1, Namensraum, `hash_algorithm` nur `sha512`/`sha256`) mit `golang.org/x/crypto/ssh` (schon direkt eingebunden, also kein neues Go-Modul). Dazu ein Parser für `allowed_signers`: Hauptperson, Option `namespaces="…"` (Pflicht), Schlüssel. Zeilen mit anderen Optionen (`cert-authority`, `valid-*`) oder anderen Typen als `ssh-ed25519` fallen weg und kommen ins Log (Zeilennummer, Grund). Geprüft wird genau: Hauptperson `release@vereinos`, Namensraum `vereinos-catalog`, Schlüssel aus einer passenden Zeile.
- **Vertrauensanker**: `packaging/allowed_signers` kommt ins `.deb` nach `/usr/share/vereinos/allowed_signers` (root, `0644`, Prüfung wie Katalogdateien: kein Symlink, Eigentümer, Rechte). Die vorhandene Zeile bekommt `namespaces="vereinos-release,vereinos-catalog"`. Annahme: Es bleibt derselbe Maintainer-Schlüssel, der Maintainer bestätigt das im Review. Neue Option `--signers` für Tests und Entwicklung.
- **Import** `vos-supervisor catalog import <datei>` (erwartet `<datei>.sig` daneben). Der Befehl prüft Signatur und Inhalt und legt beide Dateien atomar unter `<dir>/catalog/` ab (`0700`/`0600`). Ein Katalog mit `issued` ≤ dem schon importierten gibt Exit-Code 2 (Schutz gegen Zurückspielen). Ausgabe: Herausgeber, `issued` und je Modul ID und Version. `vos-supervisor catalog show` zeigt den importierten Stand. Exit-Codes wie sonst: 0 ok, 1 Laufzeitfehler, 2 ungültige Signatur, ungültiger Inhalt oder älter.
- **Zusammenführen** in `readCatalog`: Der Supervisor liest Paket-Katalog und signierten Katalog bei jeder Anfrage neu und **prüft die Signatur jedes Mal**. Ist sie ungültig, zählt nur der Paket-Katalog (Log ohne Inhalt). Je ID gilt:
  - Ist die Version im signierten Katalog neuer, gilt sein Eintrag (Manifest und Pin).
  - Bei gleicher Version müssen Digest und Manifest (kanonisch) gleich sein. Sonst gilt der Paket-Eintrag, und der Konflikt kommt ins Log.
  - Ist sie älter, gilt der Paket-Eintrag.
  - IDs, die nur im signierten Katalog stehen, sind normal installierbar.

  `catalogEntry` bekommt `source` (`package`/`signed`). `install`, `update`, `GET /v1/catalog` und der Transport nutzen das ohne eigene Änderung. `core/internal/transport` bleibt unberührt.
- **Signieren** `scripts/catalog-sign <ausgabe> [schlüssel]`, gebaut wie `scripts/release-sign`. Das Skript baut den Katalog aus `modules/*/module.json` und `packaging/module-images.json`, nur aus eingetragenen Pins. Es signiert mit `ssh-keygen -Y sign -n vereinos-catalog` und prüft sofort mit `ssh-keygen -Y verify`. Für Tests gibt es die Variablen `VOS_ALLOWED_SIGNERS` und `VOS_CATALOG_ROOT`.
- **Doku**:
  - `docs/supervisor.md`: Abschnitt „Signierter Katalog“ (Format, Import, Vorrang, Restrisiko) und Befehlsübersicht.
  - `docs/installation.md`: Katalog einspielen und `allowed_signers` im Paket. Der Satz „Noch nicht enthalten …“ wird angepasst.
  - `CONTRIBUTING.md`: Katalog signieren.
- **Keine Kern-Migration**: Der Kern ist nicht betroffen. 0038 bleibt frei.

## Nicht im Umfang
- Update über Socket und Oberfläche sowie die Zustimmung der Administration bei geänderten Rechten, `egress`, `ingress`, `database` oder `provides` (20b-ii). `consentChanges` bleibt unverändert.
- Module Dritter. Das Format hat dafür schon `publisher`, akzeptiert wird in diesem Job aber nur `vereinos`.
- Katalog aus dem Netz laden, automatische Updates, Kern-Updates (apt bleibt Handarbeit), cosign/Sigstore.

## Akzeptanzkriterien
1. Tabellentest `sshsig`: Mit `ssh-keygen -Y sign` erzeugte Signaturen sind gültig. Die Fixtures liegen in `testdata`, ein Test erzeugt sie neu, wenn `ssh-keygen` da ist, und wird sonst übersprungen. Ungültig sind: falscher Namensraum, ein Schlüssel nicht in `allowed_signers`, eine Zeile ohne `namespaces=`, eine falsche Hauptperson, ein geänderter Inhalt (ein Byte), `hash_algorithm` `md5`, ein abgeschnittener Armor und ein RSA-Schlüssel.
2. Der `allowed_signers`-Parser liest `packaging/allowed_signers` mit genau einem Schlüssel für `vereinos-catalog` und `vereinos-release`. Kommentare, Leerzeilen und unbekannte Optionen werden wie beschrieben behandelt.
3. `catalog import`: Ein gültiger Katalog wird abgelegt (Rechte geprüft). Diese Fälle geben Exit-Code 2 und ändern nichts: ungültige Signatur, fehlende `.sig`, unbekanntes Feld, doppelte ID, ein Manifest mit anderer `id`/`version`, ein Digest im falschen Format, `publisher` ≠ `vereinos`, `issued` nicht neuer.
4. Tabellentest Zusammenführen:
   - Ist die signierte Version neuer, liefern `findCatalog` und `GET /v1/catalog` die neue Version mit Pin.
   - Bei gleicher Version mit anderem Digest gilt der Paket-Eintrag, das Log nennt nur die ID.
   - Ist die signierte Version älter, gilt der Paket-Eintrag.
   - Eine nur signierte ID ist installierbar.
   - Wird `catalog/vereinos-catalog.json` nach dem Import verändert, zählt nur der Paket-Katalog.
5. `update <id>` (Fake-Docker) zieht nach dem Import einer neueren signierten Version `<image>@<digest>` aus dem signierten Katalog. Ändert das signierte Manifest Rechte, endet `update` weiter mit `consent_required` bzw. Exit-Code 2, ohne Pull.
6. `scripts/catalog-sign` mit einem Testschlüssel (`VOS_ALLOWED_SIGNERS`) erzeugt einen Katalog, den `catalog import` annimmt. Ohne passende Zeile in `allowed_signers` gibt es Exit-Code 1, mit leerer `module-images.json` Exit-Code 2.
7. `build-deb` legt `/usr/share/vereinos/allowed_signers` an (Test in `packaging_test.go`).
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Der Pin kommt weiter nur aus root-eigenen Paketdateien oder aus einem Katalog, den der Release-Schlüssel signiert hat. Ein übernommener Kern kann keinen Katalog einspielen, weil es dafür keinen Socket-Endpunkt gibt. Auch wer den Supervisor-Ordner beschreiben kann, kann ohne Schlüssel nur ältere signierte Kataloge zurücklegen. Bei jedem Lesen wird erneut geprüft, und ältere Versionen weist `not_newer` ab. Restrisiko: Ein zurückgelegter älterer Katalog kann einen neueren verbergen, das steht so in der Doku.
- Der Vertrauensanker ist `/usr/share/vereinos/allowed_signers` aus dem signierten Paket, nie eine Datei aus dem Import.
- Ein Modul im signierten Katalog bekommt keine Rechte ohne Zustimmung. Neue Module zeigen ihre Rechte wie bisher vor der Installation, bei Updates gilt weiter `consentChanges`.
- Keine personenbezogenen Daten. Logs enthalten nur IDs, Versionen, Digests, Fingerabdruck und Fehlerart, nie Dateiinhalt.
- Modulgrenzen: nur Supervisor und `packaging/`/`scripts/`, kein Kern-Paket, kein Modul.

## Vorbild
OpenSSH `ssh-keygen -Y` (SSHSIG) wie bei der Release-Signatur aus #30. Home Assistant: Add-on-Store mit Versionsliste und Images per Digest. Wir übernehmen die Idee einer Versionsliste getrennt vom Paket, aber ohne Netzabruf und mit Schutz gegen Zurückspielen über `issued`.

## Später
- **20b-ii:** Update über den Socket (Auftrag `update`, `update_available` in `GET /v1/catalog`) und die Oberfläche (`admin-modules.tsx`, Assistent mit Rechte-Vergleich, „Später“/„Jetzt nicht“, frische Bestätigung, Recht `core.modules.manage`, Prüfprotokoll). Dazu die Zustimmung der Administration bei geänderten `permissions`/`egress`/`ingress`/`database`/`provides`: Der Kern speichert die Freigabe für genau Manifest-Hash und Version, und der Supervisor erlaubt die Änderung nur gegen diesen Hash (dafür ggf. Migration).
- **20b-iii:** Kataloge Dritter: `/etc/vereinos/allowed_signers` mit je Anbieter einer Zeile und eigenem Namensraum (`vereinos-catalog-<anbieter>`). IDs des Anbieters `vereinos` haben Vorrang, und `state.json` merkt sich den Herausgeber: Ein Update kommt nur vom selben Herausgeber.
- Katalog als Release-Datei auf Codeberg und Import per URL, Import über die Oberfläche (die Signatur macht den Weg über den Kern unkritisch).
