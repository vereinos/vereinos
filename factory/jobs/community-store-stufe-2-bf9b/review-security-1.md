# Security-Review Runde 1
## Befunde
1. [niedrig] docs/module-anbieten.md:12 – Die Datenschutzpflichten eines Moduls kommen nur indirekt über die Pflicht-Endpunkte vor. Es fehlen kurze Hinweise, die für Fremdmodule ebenso gelten: keine personenbezogenen Daten in Logs, Zweck und Löschfrist je Datenart über `/vos/records`, Pseudonymisierung vor KI-Aufrufen und nur die nötigen `permissions` im Manifest (Vereine stimmen den Rechten zu, also besser wenige verlangen) → Unter „Voraussetzungen“ einen Punkt „Datenschutz im Modul“ mit diesen vier Pflichten ergänzen und auf `sdk/pflicht-endpunkte.md` und `architektur.md` verweisen.
2. [niedrig] docs/module-anbieten.md:181-185 – Bei verlorenem oder fremd gewordenem Schlüssel fehlt der Hinweis, dass der alte Schlüssel bis zum neuen Abo des Vereins weiter gilt und ein Angreifer bis dahin signierte Updates anbieten kann (Installation nur mit Zustimmung). → Einen Satz ergänzen: Vereine sollen bis zum neuen Abo keine Updates dieses Anbieters annehmen und das Abo sofort beenden. Den Verlust vom Diebstahl trennen; nur beim Diebstahl ist Eile nötig.
## Ohne Befund geprüft
- Filter: `from` geht durch `isPublisher` (gleiche Regel wie beim Kurznamen, ohne `vereinos`-Präfix) und muss in den vorhandenen Herkünften stehen. Gerendert wird er nur als React-Text, nie als HTML, Pfad oder Adresse. Keine neuen Endpunkte, Rechte oder gespeicherten Daten. Rechte prüft weiter der Server (Katalog nur mit `core.modules.manage`).
- Die Vitest-Datei `admin-modules-origin.test.tsx` läuft grün (14 Tests).
- Schlüssel: Ed25519 und den privaten Schlüssel nie ins Repository oder auf den Katalog-Server. Signiert wird auf einem eigenen Rechner, mit Passphrase und Sicherung. Der Fingerabdruck geht auf einem zweiten Weg weiter.
- Signatur: Namensraum `vereinos-catalog-<p>`, Form der `allowed_signers`-Zeile, Hauptperson, Hashes und das Abschneiden des Kommentars stimmen mit `supervisor-schnittstelle.md` überein. Vor dem Hochladen wird lokal mit `-Y verify` geprüft.
- Pinning: Digest des Multi-Arch-Index statt Tag, Tags sind nur für Menschen, alte Digests bleiben für den Rückbau abrufbar. Der Zusammenhang mit `image.json` und dem Katalogeintrag ist richtig beschrieben.
- Schutz gegen Zurückspielen: `issued` muss steigen, höchstens 24 h in der Zukunft. Bei einem neuen Abo wird der Stand zurückgesetzt, was zu Schritt 3 beim Schlüsselwechsel passt.
- Abruf: Die Grenzen (https, keine privaten Netze, 3 Weiterleitungen, 30 s, Kennung) entsprechen der maßgeblichen Schnittstelle. Der DSGVO-Hinweis für Anbieter zu IP-Adresse und Uhrzeit ist vorhanden. Kataloge enthalten keine personenbezogenen Daten.
- Lieferkette: keine neuen Abhängigkeiten. Die Anleitung verlangt Lizenzdateien und SBOM im Image.
Urteil: OK
