# Modul-Vorlage „beispiel“

Die kleinste lauffähige Vorlage für ein eigenes Modul von VereinOS. Sie nutzt nur die Go-Standardbibliothek und das SDK (`vereinos.org/vereinos/sdk`), nie Pakete des Kerns. Die Prüfungen von VereinOS (`./scripts/check`) bauen und testen sie bei jeder Änderung mit, damit sie zum aktuellen Modulvertrag passt.

Was sie kann:

- die Pflicht-Endpunkte `/vos/health`, `/vos/export`, `/vos/erase` und `/vos/records` nach [Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md),
- jeden Aufruf unter `/vos` vorher mit dem Aufruf-Token des Kerns prüfen (`vosauth.VerifyCall`, JWKS über `vosauth.NewCache`) und sonst einheitlich ablehnen (`vosauth.Reject`),
- als Platzhalter je Zugang genau ein Feld speichern, den Tag, an dem das Modul ihn zuerst gesehen hat, in `first-seen.json` im Datenordner; `/vos/records` nennt dazu Zweck und Löschfrist,
- den Test `conformtest.Run` aus dem SDK bestehen, auch ohne und mit gefälschtem Token.

Was sie nicht hat: Oberfläche, Anmeldung, Rechte. Dafür sind die offiziellen Module unter `modules/` Vorbild.

## Eigenes Modul daraus machen

1. Den Ordner `templates/module` an einen eigenen Ort kopieren, etwa in ein neues Git-Repository.
2. In `go.mod` den Modulpfad `example.org/vereinos-beispiel` durch euren ersetzen.
3. Die Zeile `replace vereinos.org/vereinos/sdk => ../../sdk` löschen und das SDK als Version beziehen: `go get vereinos.org/vereinos/sdk@main` (bis zum ersten SDK-Tag eine Pseudo-Version, danach etwa `@v1.202612.0`), dann `go mod tidy`.
4. In `module.json` `id`, `name` und `image` ändern. Die ID beginnt am besten mit eurem Kurznamen (siehe [Module anbieten](../../docs/module-anbieten.md#manifest)). Den Ordner `cmd/beispiel` dürft ihr umbenennen; dann auch den Pfad im `Dockerfile`.
5. `go test ./...` und `go build ./cmd/beispiel` laufen lassen, dann das Manifest prüfen, wie es [Module anbieten](../../docs/module-anbieten.md#manifest) beschreibt.
6. Den Platzhalter durch eure Daten ersetzen. Jede neue Art personenbezogener Daten bekommt einen Eintrag in `records` (`cmd/beispiel/main.go`) mit Zweck und Löschfrist und gehört in Export und Löschung.

Das `Dockerfile` baut aus dem Ordner der Kopie ein Image ohne root (Benutzer 65532) mit gepinntem Bau-Image. Im Repository von VereinOS baut es nicht, weil das `replace` auf `../../sdk` außerhalb des Build-Kontexts zeigt. Wie ihr Image, Lizenztexte, SBOM und signierten Katalog veröffentlicht, steht in [Module anbieten](../../docs/module-anbieten.md).

## Einstellungen

| Variable | Bedeutung |
| --- | --- |
| `VOS_OIDC_ISSUER` | Aussteller der Aufruf-Tokens, die öffentliche Adresse des Kerns (Pflicht) |
| `VOS_MODULE_ID` | ID aus `module.json`; setzt der Supervisor (Pflicht) |
| `VOS_CORE_URL` | Rückweg zum Kern, etwa `http://core:8080`; dort liegt der JWKS (Pflicht) |
| `VOS_DATA_DIR` | Datenordner (Standard `/data`) |

Fehlt eine Pflicht-Angabe, endet das Programm mit Exit-Code 2. Das Modul lauscht auf Port 8080, wie `ingress` im Manifest sagt.

## Warum die Vorlage so ist

- **`ingress` ohne Oberfläche:** Der Kern ruft `/vos/*` über den Weg des Ingress auf, und nur damit hat das Modul den Rückweg zum JWKS ([Kern erreichen](../../sdk/kern-erreichen.md#grenzen)). Von außen beantwortet der Kern `/vos` selbst mit `404`; alles andere beantwortet die Vorlage mit `404`. VereinOS behandelt das installierte Modul deshalb als Modul mit Oberfläche: Wer es öffnet, landet bei `404 not_found`. Eure Kopie sollte unter `/` eine eigene Seite ausliefern.
- **`.dockerignore` als Allowlist:** Nur `go.mod`, `go.sum` und `cmd/` (ohne Tests) gehen in den Build-Kontext. So landen `.git`, eine lokale `.env` oder ein Test-Datenordner mit Daten von Personen nie beim Docker-Daemon oder einem entfernten Builder. Wer neue Ordner braucht, nimmt sie dort ausdrücklich auf.
- **`"database": "sqlite"`:** Nur damit bekommt das Modul ein Volume unter `/data`, das bleibt und gesichert wird ([Backup](../../docs/backup.md)). Der Container selbst ist schreibgeschützt.
- **`permissions: []`, `egress: false`:** Das Modul braucht keine Rechte am Kern und keine Verbindung nach außen. Jedes Recht und jedes Ziel muss der Verein bestätigen; weniger ist leichter zu vertreten.
- **Keine Logs mit Personenbezug:** Abgelehnte Aufrufe loggen nur den Pfad, nie Query, Subject oder Token.

Weitere Gründe für solche Grenzen gehören an Ort und Stelle erklärt; wie, steht in [Erklärt, warum](../../docs/erklaert-warum.md).

## Verantwortung

Ein Modul, das ihr aus dieser Vorlage baut und selbst anbietet, ist ein fremdes Modul (Stufe 3 nach [Projektführung, Wer verantwortet was](../../docs/projektfuehrung.md#wer-verantwortet-was)): Ihr entscheidet und verantwortet es selbst, mit eigenem Katalog und eigenem Schlüssel. Die Vorlage selbst wird nie veröffentlicht; sie steht in keinem Katalog und hat kein Image.
