## Runde 1
Status: FERTIG
Commits: 858b354e7 Move module images from Codeberg to ghcr.io/vereinos
Geändert:
- `modules/{beitraege,chat,finanzen,imkerei,spenden}/module.json`: `image` = `ghcr.io/vereinos/vereinos-<id>`, Versionen unverändert.
- `modules/chat/Dockerfile`, `modules/chat/README.md`, `docs/supervisor.md`, `docs/architektur.md:94`, `docs/supervisor-schnittstelle.md`: Beispiele auf ghcr.io (Satz zum Go-Modulnamen unverändert).
- `core/internal/manifest/manifest.go`: Beispiel in der Fehlermeldung auf `ghcr.io/vereinos/vereinos-imkerei`.
- `core/internal/manifest/manifest_test.go`: `TestImage` prüft `ghcr.io/vereinos/vereinos-imkerei` und `codeberg.org/acme/x` als gültig und, dass jede Image-Fehlermeldung das ghcr.io-Beispiel nennt.
- `scripts/release`: Kopfkommentar nennt `docker login ghcr.io`; Kommentar zu `tag_missing` nennt die ghcr.io-Antworten und dass `denied`/`unauthorized` nicht zählen. Logik unverändert (deckte `not found`/`manifest unknown`/`name unknown` schon ab); Fehlermeldungen ergeben `docker login ghcr.io` über `${image%%/*}`.
- `packaging/pins_test.go`: `TestReleaseTagMissing` läuft alle Fälle für eine ghcr.io- und eine Codeberg-Referenz (`codeberg.org/acme/…`), neu dazu `denied` und eine 403-Antwort ohne Referenz.
- `docs/installation.md`: `docker login ghcr.io` mit Classic-Token `write:packages` über `--password-stdin`, neuer Absatz „Pakete öffentlich stellen“, Abnahme nach `docker logout ghcr.io` mit `ghcr.io/vereinos/vereinos-imkerei`; kein `docker login codeberg.org` mehr.
- `CONTRIBUTING.md`: Satz zur Registry auf ghcr.io, mit „bis 2026.12.4 lagen sie bei Codeberg“.
- Testdaten mechanisch umgestellt: Go-Tests in `core/` (inkl. `core/internal/supervisor/testdata/*` und Goldens), `sdk/testdata/**`, `web/app/src/**/*.test.ts(x)`, `web/e2e/flows/core/*.spec.ts`. Die Goldens sind per Ersetzung entstanden; `TestCompose…` vergleicht sie gegen die frische Ausgabe und ist grün, also identisch mit einer Neuerzeugung.
- `core/internal/supervisor/{catalog,publishers,signedcatalog}_test.go`: In der Prüfung „Log zeigt keinen Inhalt“ steht jetzt `"ghcr.io"` statt `"codeberg.org"` (siehe Review-Punkte/Hinweise).
- `packaging/module-images.json`: unverändert.

Prüfungen: ./scripts/check – grün (Web nach `pnpm install --frozen-lockfile` im Worktree). `git grep 'codeberg.org/oerm/vereinos-'` außerhalb von `factory/` leer; in `factory/` stehen nur alte Job-Akten und Backlog-Historie, die ich bewusst nicht umschreibe.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung von der Spec (begründet):** Die Spec sagt, die Prüfungen mit `codeberg.org` in `catalog_test`, `publishers_test`, `signedcatalog_test` bleiben. Dort sichert der String aber ab, dass der Image-Host *nicht* im Log steht. Nach der Umstellung wäre `"codeberg.org"` dort wirkungslos; mit `"ghcr.io"` prüft der Test wieder dasselbe wie vorher. Die Fälle, die bewusst einen fremden Host prüfen (`codeberg.org/other/imkerei` in `update_test`, `codeberg.org/x/…` in `pins_test`, `supervisor_test`), sind unverändert.
- **Annahme der Spec stimmt nicht: Die Digests ändern sich.** `module.json` liegt im Modulordner und damit in `Dockerfile.inputs`; dieser Commit setzt die Epoche aller fünf Module neu (bei Chat auch Dockerfile/README). `scripts/release` baut also neue Digests. Auf ghcr.io gibt es noch nichts, darum pusht es ohne Konflikt; `dist/2026.12.5/module-images.json` weicht dann von `packaging/module-images.json` ab, und das Skript verlangt am Ende einen Pull Request (Schritt 5 unten). Die Modulversionen bleiben gleich, weil die alten Tags nur auf Codeberg liegen. Test-VMs mit Codeberg-Images bekommen kein Update angeboten (wie in der Spec gewollt).
- Kein Push, kein Login, kein Registry-Zugriff, `dist/` nicht angefasst.

### Für den Release-Lauf

Ersetzt durch die Liste am Ende von Runde 3.

## Runde 2
Status: FERTIG
Commits: c15972936 Explain publishing module images step by step
Geändert:
- `docs/installation.md`: neuer Abschnitt „Modul-Images veröffentlichen (Maintainer)“ mit sechs Schritten (Token, Anmelden, Release, Pakete öffentlich stellen, ohne Anmeldung prüfen, Token löschen), jeder Befehl im eigenen Block mit erwarteter Ausgabe. Die Anmeldung ist kein Punkt der langen Liste mehr, sondern ein eigener Schritt; der Release-Block und die Liste verweisen darauf. Neuer Satz: unveränderlicher Tag gilt je Registry, Codeberg und ghcr.io haben für dieselbe Modulversion verschiedene Digests, maßgeblich ist der Pin. Die alten Absätze „Pakete öffentlich stellen“ und „Abnahme“ sind in den neuen Abschnitt aufgegangen.
- Diese Datei: Die Liste „Für den Release-Lauf“ unten ersetzt die aus Runde 1.
Prüfungen: ./scripts/check – grün
Review-Punkte:
- security 1 (Token eng halten): behoben, mit der Korrektur des Maintainers. `repo` lässt sich bei Classic-Tokens mit `write:packages` nicht abwählen; die Doku sagt das offen (Schreibzugriff auf Code in allen Repositories des Kontos) und verlangt deshalb: Laufzeit ein Tag, erst am Release-Tag anlegen, nur über `--password-stdin`, sofort nach dem Hochladen `docker logout` und Token löschen, bei Verdacht sofort löschen. Der Satz zum Credential-Store ist ehrlich gefasst (ohne Helper base64 in `~/.docker/config.json`). Dauerlösung GitHub Actions mit `GITHUB_TOKEN` steht als „Später“ in der Doku.
- security 2 (Digest je Registry): behoben, Satz in `docs/installation.md`.
- ux 1 (Login unsichtbar, Erwartung): behoben (`Login Succeeded`, „beim Einfügen erscheint nichts“). Die `read -rs`-Variante habe ich nicht übernommen: Ein Befehl mit Strg+D ist für Ungeübte einfacher als drei Zeilen Shell.
- ux 2 (Schleife, Fundort der Modulversion, Erfolgsausgabe): behoben.
- ux 3 (Paketname abtippen, Public ausgegraut, Paket erst nach Push): behoben.
- ux 4 (`not found` normal, Weg bei `denied` inkl. SSO): behoben.
- ux 5 (Ausgabe von `docker logout`): behoben.
- ux 6 (Meldung bei privatem Paket): behoben (`unauthorized`/`denied`/`not found`, Zeile `PROBLEM (digest none, 0 platforms)`, Verweis auf Schritt 4).
- ux 7 (`cp` für die Pins): behoben, unten Schritt 7.
- ux 8, 9 (Verweis statt langer Liste, warum abmelden): behoben.
- code 1 (Pins-PR vor `catalog-sign` mergen): behoben, unten Schritt 7.
- code 2–4, ohne Handlungsbedarf.
Hinweise für Reviewer: Die erwartete Ausgabe des Prüf-Loops nennt die heutigen Modulversionen; sie gelten, solange `module.json` sie nicht ändert. Wie GitHub-Oberfläche und Fehlermeldungen von ghcr.io genau aussehen, konnte ich ohne Registry-Zugriff nicht nachprüfen; die Texte nennen deshalb mehrere mögliche Meldungen.

### Für den Release-Lauf (gilt ab Runde 2)

Ersetzt durch die Liste am Ende von Runde 3.

## Runde 3
Status: FERTIG
Commits: 5546d213f Use interactive docker login in the release steps
Geändert:
- `docs/installation.md`: Anmeldung jetzt interaktiv `docker login ghcr.io -u <github-name>` (Docker fragt `Password:` und blendet die Eingabe aus), erwartete Ausgabe mit der Warnung zur unverschlüsselten Ablage und `Login Succeeded`, Hinweis bei Fehlschlag (Docker läuft nicht / `unauthorized`). Alle Aussagen zu `--password-stdin` und Strg+D sind weg; „nie als Befehlsargument, nie in eine Datei“ bleibt. Bei `denied`/`unauthorized`: neuen Token anlegen und den alten sofort löschen. SSO-Satz mit Leerzeile abgesetzt. Schritt 3 erklärt `<version>` und die Dauer (Minuten bis über eine halbe Stunde), der verschachtelte Satz zu `not found` ist gekürzt. Prüfschleife: `release=` als anzupassende Zeile markiert. Neuer Schritt 7 „Pins übernehmen“ mit `cp`, Commit, Pull Request und „vor `catalog-sign` mergen“.
- Diese Datei: alte Listen entfernt, die gültige steht unten.
Prüfungen: ./scripts/check – grün
Review-Punkte:
- security-2 1 (`--password-stdin` zeigt den Token): behoben durch die interaktive Anmeldung (Vorgabe des Koordinators, vom Maintainer erprobt). Damit entfällt auch der Weg in den Shell-Verlauf durch zu frühes Einfügen, weil erst bei `Password:` eingefügt wird.
- security-2 2 (alten Token löschen): behoben, in installation.md Schritt 2 und 3 und unten.
- ux-2 1 (Pins in installation.md): behoben, Schritt 7.
- ux-2 2 (SSO-Leerzeile): behoben.
- ux-2 3 (Strg+D, Fehlschlag der Anmeldung): Strg+D entfällt; Fehlerhinweis ergänzt.
- ux-2 4 (Dauer, `<version>`, verschachtelter Satz): behoben.
- ux-2 5 (`release` anpassen): behoben (Kommentar in der Zeile und Satz davor). Das Format von `module.json` legt `packaging/write-pins` fest (genau eine Zeile `"version": "…",`), deshalb kein weiterer Hinweis.
- ux-2 6 (abweichender Digest → nicht signieren): behoben, unten Schritt 5.
Hinweise für Reviewer: Der Wortlaut der Docker-Warnung ist aus dem Gedächtnis und mit `…` gekürzt; der Pfad hängt vom Benutzer ab.

### Für den Release-Lauf (gilt ab Runde 3)

Alles im Ordner des Repositorys, auf dem Rechner, auf dem gebaut wird. Ausführlich: `docs/installation.md`, Abschnitt „Modul-Images veröffentlichen (Maintainer)“.

**1. Token anlegen, erst am Release-Tag.** Im Browser öffnen: `https://github.com/settings/tokens/new?scopes=write:packages`. GitHub setzt den Bereich `repo` zwingend mit. Der Token darf damit Code in allen Repositories ändern, auf die das Konto Zugriff hat. Deshalb unter *Expiration* „Custom“ wählen und als Ablauf den nächsten Tag eintragen. Den Token nie in eine Datei schreiben und nie in einen Befehl tippen.

Nutzt die Organisation SSO: beim Token *Configure SSO* → `vereinos` freigeben.

**2. Anmelden.** `<github-name>` durch den eigenen GitHub-Namen ersetzen:

```sh
docker login ghcr.io -u <github-name>
```

Docker fragt `Password:`. Jetzt den Token einfügen und Enter drücken; die Eingabe bleibt unsichtbar. Erwartete Ausgabe:

```
WARNING! Your credentials are stored unencrypted in '/home/<name>/.docker/config.json'.
…
Login Succeeded
```

Die Warnung heißt: Der Token liegt base64-kodiert, also praktisch lesbar, in `~/.docker/config.json`. Darum Schritt 5 und 6 nicht vergessen. Bei `Cannot connect to the Docker daemon` Docker starten. Bei `unauthorized` den Token neu kopieren, sonst neuen Token anlegen und den alten sofort löschen.

**3. Release bauen und Images hochladen.**

```sh
./scripts/release 2026.12.5
```

Das dauert einige Minuten bis über eine halbe Stunde; Fenster offen lassen. Erwartete Ausgabe unter `→ module images`: je Modul eine Zeile `<id>: ghcr.io/vereinos/vereinos-<id>:<Modulversion> (Source-Date-Epoch …)`. Am Ende meldet das Skript, dass `module-images.json` von `packaging/module-images.json` abweicht. Das ist diesmal erwartet, weil die Digests neu sind. Dass Tag und Paket auf ghcr.io noch fehlen (`not found`, `manifest unknown`), ist beim ersten Lauf normal; das Skript lädt dann hoch.

Bricht es mit `denied` oder `unauthorized` ab: In `https://github.com/settings/tokens` prüfen, ob der Token `write:packages` hat, nicht abgelaufen und (bei SSO) freigegeben ist. Sonst neuen Token anlegen, den alten sofort löschen und Schritt 2 wiederholen.

**4. Pakete öffentlich stellen**, für `beitraege`, `chat`, `finanzen`, `imkerei`, `spenden`:
1. `https://github.com/orgs/vereinos/packages` öffnen. Ein Paket erscheint erst nach dem ersten Push; sonst neu laden.
2. Paket `vereinos-<id>` öffnen → *Package settings*.
3. *Change visibility* → *Public*. GitHub verlangt den Paketnamen: `vereinos-<id>` eintippen, bestätigen. Ist *Public* grau: `https://github.com/organizations/vereinos/settings/packages` öffnen, öffentliche Pakete erlauben (nur als Owner der Organisation), zurück.
4. Auf der Paketseite *Connect repository* → `vereinos/vereinos`.

**5. Abmelden und ohne Anmeldung prüfen.**

```sh
docker logout ghcr.io
```

Erwartete Ausgabe:

```
Removing login credentials for ghcr.io
```

Dann alle fünf Images prüfen. Die Modulversion steht in `modules/<id>/module.json` im Feld `version`; die Schleife liest sie selbst. Die erste Zeile an die Release-Version anpassen:

```sh
release=2026.12.5   # anpassen: Version des Release
for id in beitraege chat finanzen imkerei spenden; do
  v=$(sed -n 's/^  "version": "\(.*\)",$/\1/p' "modules/$id/module.json")
  ref="ghcr.io/vereinos/vereinos-$id:$v"
  digest=$(docker buildx imagetools inspect --format '{{printf "%s" .Manifest.Digest}}' "$ref")
  platforms=$(docker buildx imagetools inspect "$ref" | grep -cE 'Platform: +linux/(amd64|arm64)$')
  if grep -qF "\"$id\": {\"version\": \"$v\", \"digest\": \"$digest\"}" "dist/$release/module-images.json" && [ "$platforms" = 2 ]; then
    echo "$id $v: ok"
  else
    echo "$id $v: PROBLEM (digest ${digest:-none}, $platforms platforms)"
  fi
done
```

Erwartete Ausgabe:

```
beitraege 2026.11.25: ok
chat 2026.11.11: ok
finanzen 2026.11.79: ok
imkerei 2026.11.22: ok
spenden 2026.11.21: ok
```

Ist ein Paket noch privat, kommt davor eine Docker-Meldung wie `ERROR: … unauthorized`, `denied` oder `not found`, und die Zeile heißt `PROBLEM (digest none, 0 platforms)`. Dann Schritt 4 für dieses Paket wiederholen. Zeigt die Zeile einen Digest, aber `PROBLEM`, ist das Image auf ghcr.io nicht das aus diesem Lauf: nicht signieren, erst klären.

**6. Token löschen**, sofort nach Schritt 5: `https://github.com/settings/tokens` → beim Token *Delete*. Bei Verdacht, dass er in fremde Hände kam, sofort löschen.

**7. Neue Pins übernehmen.**

```sh
git switch -c release-pins-2026.12.5
cp dist/2026.12.5/module-images.json packaging/module-images.json
git add packaging/module-images.json
git commit -m "Pin module images of 2026.12.5"
```

Danach pushen und den Pull Request öffnen. Der PR muss gemergt sein, bevor `scripts/catalog-sign` läuft, sonst signiert der Katalog die alten Pins.

Gut zu wissen: Dieselbe Modulversion hat bei Codeberg (bis 2026.12.4) und bei ghcr.io verschiedene Digests. „Ein Tag ändert sich nie“ gilt je Registry; maßgeblich ist immer der Pin im Paket.

**8. Signieren und veröffentlichen** wie gewohnt: `scripts/release-sign`, dann die Dateien aus `dist/2026.12.5/` als GitHub-Release zum Tag `v2026.12.5` hochladen.

**9. Abnahme auf einer frischen VM** mit `get.sh`: Imkerei aus dem Katalog installieren. Es darf kein `not_pinned` und kein `pull_failed` kommen.

**10. Externer `testverein-katalog`:** auf `ghcr.io/vereinos/vereinos-<id>` umstellen und neu signieren (nach dem Merge aus Schritt 7).

**11. Codeberg-Pakete** erst nach erfolgreicher Abnahme entfernen, mit Hinweisseite.

**Später:** Bauen und Hochladen mit GitHub Actions und dem `GITHUB_TOKEN` des Workflows (kurzlebig, nur Paketrechte). Dann entfällt der persönliche Token.
