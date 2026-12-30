# Module anbieten

Diese Anleitung ist für alle, die Module für VereinOS außerhalb dieses Repositorys bauen und Vereinen anbieten wollen, etwa als Dienstleister. Sie zeigt den Weg vom Manifest bis zum signierten, veröffentlichten Katalog, den ein Verein unter **Verwaltung → Module → Anbieter** einträgt. Als Beispiel dient der Herausgeber `acme` mit dem Modul `acme-lager`.

Maßgeblich für Formate, Grenzen und Prüfungen ist [Supervisor-Schnittstelle, Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter) (mit dem Format unter [Signierter Katalog](supervisor-schnittstelle.md#signierter-katalog)); diese Seite zeigt den Ablauf und verweist dorthin, statt Regeln zu wiederholen. Was die Vereine dabei sehen, steht in der Hilfe [Module anderer Anbieter](hilfe/de/module-anbieter.md).

Vorbild ist die Anleitung von Home Assistant für eigene Add-on-Repositories: Ein Anbieter veröffentlicht eine Liste mit Versionen und Images, die Vereine tragen sie selbst ein. Eine zentrale Freigabe durch VereinOS gibt es nicht: Ein Modul, das ihr selbst anbietet, ist ein fremdes Modul (Stufe 3 nach [Projektführung, Wer verantwortet was](projektfuehrung.md#wer-verantwortet-was)), und ihr verantwortet es selbst. Einen sicheren Anfang gibt die [Modul-Vorlage](../templates/module/README.md) mit Pflicht-Endpunkten und Konformitätstest, die nur das SDK nutzt.

## Voraussetzungen {#voraussetzungen}

- Ein Modul ist ein eigener Container, der nur über die Kern-API spricht ([Architektur, Modul-Vertrag](architektur.md#4-modul-vertrag)). Die Verträge stehen unter [`sdk/`](../sdk/), das Schema des Manifests in [`sdk/module.schema.json`](../sdk/module.schema.json).
- Jedes Modul hat die Pflicht-Endpunkte `/vos/health`, `/vos/export`, `/vos/erase` und `/vos/records` ([Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md)). Ohne sie kann ein Verein Auskunft und Löschung nach DSGVO nicht erfüllen.
- Datenschutz im Modul: Personenbezogene Daten gehören nie in Logs. Jede Datenart nennt Zweck und Löschfrist über `/vos/records`. Vor Aufrufen einer KI werden Daten pseudonymisiert. Im Manifest stehen nur die `permissions`, die das Modul wirklich braucht: Vereine stimmen jedem Recht zu, und wenige Rechte sind leichter zu vertreten ([Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md), [Architektur](architektur.md)).
- Module in Go nutzen für Aufruf-Token, Anmeldung, Datenschlüssel und Vertragsprüfung das SDK, ein eigenes Go-Modul ohne Abhängigkeiten außer der Standardbibliothek: `go get vereinos.org/vereinos/sdk@v1.202612.0` (Tags `sdk/v1.JJJJMM.N`; `@main` nur für noch nicht veröffentlichte Änderungen, bis zum nächsten SDK-Etikett auch für [Import-Listen](../sdk/pflicht-endpunkte.md#import-von-listen-optional)). Die Pakete heißen `vereinos.org/vereinos/sdk/vosauth`, `…/vosdatakey` und `…/vosconform` ([Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md)).
- Werkzeuge: Docker mit `buildx` (für Images für amd64 und arm64; `rewrite-timestamp` braucht BuildKit 0.13 oder neuer), OpenSSH 8.2 oder neuer (`ssh-keygen -Y`), ein Webserver mit öffentlicher `https`-Adresse und eine Container-Registry, aus der Vereine ohne Anmeldung ziehen können.
- Ein Checkout des VereinOS-Repositorys (`git clone https://github.com/vereinos/vereinos.git`) mit Go oder Docker, denn `vos module validate` läuft daraus über `./scripts/go-run`.

## Manifest schreiben und prüfen {#manifest}

Das Manifest `module.json` beschreibt ID, Version, Name, Image, Rechte und Grenzen des Moduls. Die ID darf jeder wählen; damit sie nicht mit Modulen von VereinOS oder anderen Anbietern zusammenstößt, beginnt sie am besten mit dem eigenen Kurznamen (siehe [Kurzname](#kurzname)):

```json
{
  "id": "acme-lager",
  "version": "2026.12.1",
  "name": { "de": "Lager", "en": "Storage" },
  "image": "registry.acme.example/vereinos/acme-lager",
  "ingress": { "port": 8080, "path": "/" },
  "permissions": ["core.members.read"],
  "resources": { "memory_mb": 128, "cpu": 0.5 }
}
```

`image` ist der Name des Repositorys ohne Tag und ohne Digest; der Supervisor zieht später nur `<image>@<digest>` aus dem Katalog. Prüfen mit dem Kommandozeilenwerkzeug aus diesem Repository:

```sh
./scripts/go-run go run ./core/cmd/vos module validate /pfad/zu/acme-lager/module.json
```

Es prüft dieselben Regeln wie der Supervisor beim Einlesen eines Katalogs. Ein Manifest, das hier durchfällt, macht später den ganzen Katalog ungültig.

**Vertragsnummer `contract`.** Ein Manifest kann oben `"contract": 1` tragen: die kleinste Nummer des [Modul-Vertrags](architektur.md#4-modul-vertrag), die ein Kern verstehen muss; fehlt sie, gilt 1. Jedes neue Feld, Recht oder jeder neue Wert einer festen Liste hebt sie. Vertrag 2 bringt das Feld `capabilities` ([Fähigkeiten](modul-faehigkeiten.md)), Vertrag 3 das Feld `provides.imports` (unten). Ein Kern ab 2026.12.6 überspringt ein Modul mit höherem `contract` einzeln und zeigt „Dieses Modul braucht eine neuere Version von VereinOS“, statt den Katalog abzulehnen; `vos module validate` meldet dann `needs a newer VereinOS (contract N, this core knows M)`. Ältere Kerne (bis 2026.12.5) kennen das Feld nicht und lehnen das Manifest ab, und damit den ganzen Katalog. **Solange ihr Vereine unter 2026.12.6 beliefert, lasst `contract` weg** (es gilt dann 1) und schreibt Format 1.

**Browser-Ziele `browser_origins`.** Lädt eure Oberfläche im Browser Bilder oder Daten von fremden Adressen (etwa Kartenkacheln), nennt sie oben im Manifest, z. B. `"browser_origins": ["https://tile.openstreetmap.org"]`: höchstens 4, jeweils `https://<DNS-Name>[:Port]` ohne Pfad, `*`, IP-Adresse und `localhost`. Nur diese erlaubt die [Obergrenze](ingress.md#csp-der-modul-seiten), die der Kern auf jede Antwort setzt; Skripte von fremden Adressen gibt es nie. Die Verwaltung sieht die Ziele und stimmt jeder Änderung beim Update zu. Das Feld gehört zu Vertrag 1, ältere Kerne (bis 2026.12.5) kennen es nicht. Web Worker von der eigenen Adresse eures Moduls dürft ihr nutzen; einen Service Worker oder WebAssembly nur als [Fähigkeit](modul-faehigkeiten.md) (unten).

**Fähigkeiten `capabilities`.** Was ein Modul über die [Obergrenze](ingress.md#csp-der-modul-seiten) hinaus braucht, fordert es oben im Manifest an, mit `"contract": 2`: `"capabilities": ["offline"]` für einen Service Worker (Offline-Betrieb), `"wasm"` für WebAssembly (`'wasm-unsafe-eval'`). Andere Werte, Doppelte und `capabilities` ohne `"contract": 2` lehnt `vos module validate` ab. Die Verwaltung wird beim Installieren oder Aktualisieren gefragt; bei Modulen, die nicht vom Projekt stammen, mit einer deutlichen Warnung und einem Häkchen. „Nicht erlauben“ installiert das Modul trotzdem, nur ohne die Fähigkeit: Eure Oberfläche muss also auch ohne Service Worker und ohne WebAssembly laufen. Die Verwaltung kann eine Fähigkeit jederzeit in der Modulansicht ausschalten; euer Service Worker meldet sich dann beim nächsten Update-Abruf ab (nach einem Update von einem älteren Kern unter Umständen erst nach rund einem Tag, beim nächsten Öffnen des Moduls danach, [Grenze beim Update](ingress.md#service-worker)), und die Caches eurer Subdomain werden geleert (IndexedDB nicht). Wer eine eigene CSP schickt, muss `'wasm-unsafe-eval'` dort selbst erlauben. Kerne bis 2026.12.6 kennen Vertrag 2 nicht und überspringen das Modul. Was ein Modul nicht darf und wie ihr es umgeht: [Was ein Modul darf](modul-faehigkeiten.md).

**Listen zum Import `provides.imports`.** Soll ein Verein seine bisherigen Tabellen in euer Modul übernehmen können, nennt mit `"contract": 3` die Listen, ihre Felder (gern mit einem kurzen Hilfetext `description`) und das Recht dafür und bietet `POST /vos/import/{kind}/check` und `/save` an ([Vertrag](../sdk/pflicht-endpunkte.md#import-von-listen-optional)). Euer Modul liest keine Dateien und sucht keine Mitglieder; das macht der Kern. Es legt nur an und ändert nie einen vorhandenen Eintrag. Mit einem Feld `type: member` bekommt es Pseudonyme von Mitgliedern und muss `subject_kind=member` bei Auskunft und Löschung beherrschen ([Mitglieder ohne Konto](../sdk/pflicht-endpunkte.md#mitglieder-ohne-konto)). **Bietet keine Liste für Einsätze und keine für Daten gesuchter Personen an.** Der Kern kann das bei euch nicht prüfen. `conformtest.Import` prüft euer Modul in einem Go-Test. Ein vollständiges Beispiel mit Mitgliedsfeld ist die [Modul-Vorlage](../templates/module/README.md). Kennungen von Mitgliedern bekommt es erst, wenn der Verein für die Liste zustimmt; ändert ihr Namen, Felder oder Recht der Liste, wird er neu gefragt. Den Assistenten im Browser bringt der Kern mit ([Import in Module](import.md#der-assistent-für-listen)): Er zeigt eure Namen und Hilfetexte als reinen Text, schlägt Spalten nach euren Feldnamen vor und bietet eine leere Tabelle als Vorlage an. Vorname und Nachname dürfen in zwei Spalten stehen; bei euch kommt trotzdem nur das Pseudonym an. Schreibt Meldungen eurer Prüfung so, dass die Person danach weiß, was sie in der Tabelle ändern soll. Kerne ab 2026.12.6, die Vertrag 3 nicht kennen, überspringen das Modul; ältere lehnen den ganzen Katalog ab (siehe „Vertragsnummer“ oben). Nehmt das Feld erst auf, wenn ihr es braucht.

## Image bauen und veröffentlichen {#image}

Das Image soll reproduzierbar sein und für `linux/amd64` und `linux/arm64` vorliegen; viele Vereine betreiben VereinOS auf einem Raspberry Pi. Wie die Module von VereinOS enthält es `/LICENSE`, `/NOTICE`, `/LICENSE-3RD-PARTY` mit den Lizenztexten aller eingebauten Pakete und eine SBOM `/sbom.cdx.json` (CycloneDX). Vorbild sind `modules/chat/Dockerfile` und `modules/imkerei/Dockerfile`; die Einzelheiten stehen in [CONTRIBUTING.md, Neues Modul](../CONTRIBUTING.md#neues-modul) (Bau-Stufen mit `--platform=$BUILDPLATFORM`, Go mit `-ldflags "-s -w -buildid="`, feste `SOURCE_DATE_EPOCH`).

Vorher an der Registry anmelden (`docker login registry.acme.example`). Das Repository muss danach öffentlich ziehbar sein, ohne Anmeldung; sonst können Vereine das Image nicht laden.

```sh
export SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)
docker buildx build --platform linux/amd64,linux/arm64 \
  --build-arg SOURCE_DATE_EPOCH \
  --output type=image,name=registry.acme.example/vereinos/acme-lager:2026.12.1,push=true,rewrite-timestamp=true \
  .
```

Danach den **Digest des Multi-Arch-Index** ermitteln, nicht den eines einzelnen Plattform-Images:

```sh
docker buildx imagetools inspect registry.acme.example/vereinos/acme-lager:2026.12.1 --format '{{json .Manifest.Digest}}'
# "sha256:<64 hex>"
```

Version und Digest gehören zusammen. Bei VereinOS selbst stehen sie als `image.json` (`{"version": …, "digest": …}`) neben dem Manifest im Paket ([Katalog](supervisor-schnittstelle.md#katalog), Absatz „Pin“). Für Dritte gibt es keine `image.json`: Dasselbe Paar steht als `version` und `digest` im Eintrag des Katalogs, und die Signatur des Katalogs deckt es. Der Tag in der Registry ist nur für Menschen da; wer ihn verschiebt, ändert nichts an dem, was bei einem Verein startet.

## Kurznamen wählen {#kurzname}

Der Kurzname `<p>` ist der Name, unter dem Vereine euch eintragen und unter dem eure Module erscheinen, etwa `acme`. Er hat 3 bis 32 Zeichen aus Kleinbuchstaben, Ziffern und Bindestrichen, beginnt mit einem Buchstaben, endet nicht mit einem Bindestrich und beginnt nie mit `vereinos` (Regel unter [Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter)). Er steht im Katalog als `publisher` und im Namensraum der Signatur; wählt ihn also einmal und behaltet ihn.

Bei den **IDs** der Module gilt (siehe Vorrang unter [Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter)):

- Bietet VereinOS dieselbe ID an, hat VereinOS Vorrang; euer Eintrag fällt bei Vereinen, die das Modul noch nicht installiert haben, weg.
- Bieten mehrere Dritte dieselbe ID an und VereinOS nicht, fallen alle weg.
- Ein installiertes Modul bleibt bei seinem Herausgeber; Updates bekommt es nur von ihm.

Mit dem Kurznamen als Anfang der ID (`acme-lager`) kommt das praktisch nicht vor.

## Schlüssel erzeugen {#schluessel}

Der Katalog wird mit einem eigenen Ed25519-Schlüssel signiert:

```sh
ssh-keygen -t ed25519 -f ~/.ssh/acme-catalog -C "acme catalog"
ssh-keygen -lf ~/.ssh/acme-catalog.pub
# 256 SHA256:<fingerabdruck> acme catalog (ED25519)
```

**Der private Schlüssel (`~/.ssh/acme-catalog`) gehört nie ins Repository und nie auf den Server, der den Katalog ausliefert.** Wer ihn hat, kann jedem Verein, der euch eingetragen hat, beliebige Module unterschieben. Signiert wird auf einem eigenen Rechner; am besten mit Passphrase und Sicherung an einem zweiten Ort. Für Verlust oder Diebstahl erzeugt ihr gleich einen zweiten Schlüssel als Ersatzschlüssel (siehe [Schlüsselwechsel und Ende](#ende)).

Den Fingerabdruck `SHA256:…` gebt ihr Vereinen auf einem **zweiten Weg** weiter, etwa am Telefon, auf Papier oder auf einer anderen Webseite als der des Katalogs. Nur so kann ein Verein erkennen, ob ihm jemand einen fremden Schlüssel untergeschoben hat.

## Katalog schreiben {#katalog}

Der Katalog heißt `vereinos-catalog.json`. Es gibt Format 1 und Format 2 ([Signierter Katalog](supervisor-schnittstelle.md#signierter-katalog)): Format 2 ignoriert unbekannte Felder oben und je Eintrag und kann einen [Ersatzschlüssel](#ende) ankündigen, lesen können es aber erst Kerne ab 2026.12.6. **Solange ihr Vereine unter 2026.12.6 beliefert, schreibt Format 1**; ein älterer Kern lehnt Format 2 als Ganzes ab. Format 1:

```json
{"format": 1, "publisher": "acme", "issued": "2026-12-07T10:00:00Z",
 "modules": [{"id": "acme-lager", "version": "2026.12.1", "digest": "sha256:<64 hex>", "manifest": {…Inhalt von module.json…}}]}
```

- `publisher` ist euer Kurzname, genau wie ihn die Vereine eintragen.
- `issued` ist der Zeitpunkt in RFC 3339 mit `Z` (UTC), etwa aus `date -u +%Y-%m-%dT%H:%M:%SZ`.
- Je Modul `id`, `version`, `digest` (Multi-Arch-Index, siehe [Image](#image)) und das ganze `manifest`; `id` und `version` müssen zu denen im Manifest passen.
- Höchstens 1 MiB und 200 Einträge, jede ID einmal, keine weiteren Felder (in Format 2 sind weitere erlaubt und werden ignoriert).

Format 2 sieht gleich aus, mit `"format": 2` und optional `"replacement_key": "ssh-ed25519 AAAA…"` (ohne Kommentar, siehe [Schlüsselwechsel](#ende)).

Ein Beispiel mit `jq`:

```sh
jq -n --arg issued "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
      --arg digest "sha256:<64 hex>" \
      --slurpfile m acme-lager/module.json \
  '{format: 1, publisher: "acme", issued: $issued,
    modules: [{id: $m[0].id, version: $m[0].version, digest: $digest, manifest: $m[0]}]}' \
  > vereinos-catalog.json
```

**Ein einziger ungültiger Eintrag macht den ganzen Katalog ungültig**, nicht nur diesen Eintrag. Der Verein behält dann den zuletzt gültigen Katalog, bekommt aber nichts Neues, und sieht in seiner Liste der Anbieter beim letzten Abruf „Katalog ungültig oder älter als der bisherige“. Prüft deshalb jedes Manifest mit `vos module validate`, bevor ihr signiert.

Ausnahme ab 2026.12.6: Ein Eintrag, dessen Manifest einen höheren `contract` nennt, als der Kern des Vereins kennt, fällt allein weg; der Rest des Katalogs gilt. `id`, `version` und `digest` dieses Eintrags müssen trotzdem stimmen. Der Verein sieht ihn als „… von <Kurzname>: Braucht eine neuere Version von VereinOS.“

In Format 2 steht jeder Feldname genau einmal und genau so geschrieben wie hier (`replacement_key`, nicht `Replacement_Key`); sonst ist der Katalog ungültig.

Ein Katalog enthält keine personenbezogenen Daten, nur Module, Versionen und Digests.

## Signieren und gegenprüfen {#signieren}

Signiert wird für den Namensraum `vereinos-catalog-<p>`:

```sh
ssh-keygen -Y sign -f ~/.ssh/acme-catalog -n vereinos-catalog-acme vereinos-catalog.json
# schreibt vereinos-catalog.json.sig
```

Vor dem Hochladen lokal gegenprüfen, mit einer eigenen `allowed_signers`-Zeile in genau der Form, die auch ein Server unter `/etc/vereinos/allowed_signers` erwartet:

```sh
echo "acme namespaces=\"vereinos-catalog-acme\" $(cut -d' ' -f1,2 ~/.ssh/acme-catalog.pub)" > allowed_signers
ssh-keygen -Y verify -f allowed_signers -I acme -n vereinos-catalog-acme \
  -s vereinos-catalog.json.sig < vereinos-catalog.json
# Good "vereinos-catalog-acme" signature for acme with ED25519 key SHA256:…
```

Der Supervisor prüft enger als `ssh-keygen` (nur `ssh-ed25519`, Hash `sha512` oder `sha256`, Hauptperson genau `<p>`); mit einem Ed25519-Schlüssel und den Befehlen oben ist das erfüllt.

## Hosten {#hosten}

Legt beide Dateien auf einen Webserver, die Signatur unter derselben Adresse mit angehängtem `.sig`:

```
https://module.acme.example/vereinos-catalog.json
https://module.acme.example/vereinos-catalog.json.sig
```

Der Kern eines Vereins holt den Katalog direkt nach dem Eintragen, danach stündlich und beim Öffnen der Modulseite, höchstens alle 15 min ([Abruf durch den Kern](supervisor-schnittstelle.md#herausgeber-im-browser-eintragen)). Das Wichtigste daraus:

- nur `https://`, ohne Benutzerdaten, Abfrage (`?…`) oder Fragment;
- öffentlich erreichbar: Ziele in privaten Netzen (etwa `192.168.…`, `10.…`), auf Loopback oder Link-Local lehnt der Kern ab;
- höchstens 3 Weiterleitungen, und auch die nur auf `https`;
- Anfrage mit der Kennung `VereinOS-Katalog/1`, ohne Cookies.

Höchstlänge der Adresse und Zeitlimit stehen dort.

Beim Abruf seht ihr die IP-Adresse des Vereinsservers und die Uhrzeit, aber keinen Vereinsnamen und keine Version. Das gehört in eure eigene Datenschutzerklärung, wenn euer Webserver Zugriffe protokolliert.

**Last:** Jeder Verein fragt bis zu stündlich und beim Öffnen seiner Modulseite, je Abo höchstens alle 15 min. Haltet den Katalog deshalb klein und als statische Datei vor, gern hinter einem CDN, und setzt `Cache-Control: max-age` auf höchstens 15 Minuten (`max-age=900`), für `<url>` und `<url>.sig` gleich. Länger zwischengespeichert, kommt ein Update entsprechend später bei den Vereinen an, und Katalog und Signatur können kurz nicht zusammenpassen.

## Was die Vereine eintragen {#eintragen}

Nennt jedem Verein drei Angaben (Ablauf für Vereine: Hilfe [Anbieter hinzufügen](hilfe/de/module-anbieter.md#abonnieren)):

1. den **Kurznamen**, etwa `acme`;
2. die **Adresse** des Katalogs, etwa `https://module.acme.example/vereinos-catalog.json`;
3. die **Schlüsselzeile** aus `~/.ssh/acme-catalog.pub` (`ssh-ed25519 AAAA… acme catalog`; der Kommentar dahinter darf aus mehreren Wörtern bestehen, VereinOS schneidet ihn ab).

Den **Fingerabdruck** nennt ihr getrennt davon auf dem zweiten Weg (siehe [Schlüssel](#schluessel)); der Assistent zeigt ihn zum Vergleich. Wer den Server selbst betreut, kann euch statt im Browser auch in `/etc/vereinos/allowed_signers` eintragen ([Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter)); die Zeile ist dieselbe wie oben beim Gegenprüfen.

## Updates herausgeben {#updates}

Für eine neue Version: Version in `module.json` erhöhen, Image bauen und veröffentlichen, Digest ermitteln, Katalog mit neuem `issued` schreiben, signieren, gegenprüfen und beide Dateien ersetzen. Die Vereine bekommen das Update mit dem nächsten Abruf angeboten, spätestens nach etwa einer Stunde; installiert wird es erst, wenn dort jemand zustimmt, bei geänderten Rechten mit erneuter Zustimmung.

- `issued` muss bei jedem Katalog **später** sein als beim vorigen: Einen gleichen oder älteren nimmt der Verein nicht an (Schutz gegen Zurückspielen). Es darf höchstens **24 Stunden** in der Zukunft liegen, gemessen an der Uhr des Vereinsservers; achtet also auf eine richtig gehende Uhr beim Signieren.
- Vereine aktualisieren ihren Kern nicht alle gleichzeitig. Ein Manifest-Feld oder Recht, das eine **ältere Kernversion** (bis 2026.12.5) nicht kennt, macht dort den ganzen Katalog ungültig; ab 2026.12.6 hebt ihr dafür `contract`, und nur dieses Modul fällt bei älteren Kernen weg (siehe Absatz „Untergrenze“ unter [Signierter Katalog](supervisor-schnittstelle.md#signierter-katalog)). Neue Felder also erst nutzen, wenn die Vereine, die ihr beliefert, eine Kernversion haben, die sie kennt; prüft das Manifest dafür auch mit `vos module validate` aus dem Tag dieser älteren Version.
- Ein Katalog nennt je ID nur eine Version. Ältere Versionen bleiben trotzdem nötig, siehe [Rückbau](#rueckbau).
- Neue Manifest-Felder und Verträge kommen nur mit den halbjährlichen Kern-Releases, eure Module erscheinen davon unabhängig ([Versionen, Module](versionen.md#module)).

## Rückbau {#rueckbau}

Nach einem gelungenen Update kann ein Verein **7 Tage** lang auf die vorige Version zurück, mit den Daten vom Beginn des Updates ([Supervisor, Rückbau](supervisor.md#rückbau)). Scheitert ein Update, setzt der Supervisor sofort selbst zurück. Damit das klappt:

- **Alte Image-Digests mindestens 7 Tage** nach dem Erscheinen der Nachfolgeversion in der Registry abrufbar lassen, besser deutlich länger: Ein Verein kann ein Update auch Wochen später einspielen und dann noch 7 Tage zurückwollen. Nicht aufräumen, was ein Katalog einmal genannt hat.
- **Nie einen Tag als Ersatz für einen Digest** nutzen, auch nicht beim Rückbau: Der Supervisor zieht nur per Digest. Einen Tag neu zu vergeben, ändert für die Vereine nichts, außer dass Menschen verwirrt sind.
- **Datenbank-Migrationen müssen einen Rückbau mit Schnappschuss vertragen:** Beim Rückbau läuft die alte Version wieder mit der Datenbank (bzw. dem Datenvolume bei SQLite) vom Beginn des Updates. Alles, was eine Migration ändert, muss deshalb dort liegen, wo der Schnappschuss es erfasst, nicht in Dateien außerhalb oder bei fremden Diensten. Die alte Version muss mit genau diesem Stand wieder starten, und die neue muss beim nächsten Update erneut von vorn migrieren können.

## Schlüsselwechsel und Ende {#ende}

Ab 2026.12.6 könnt ihr einen **Ersatzschlüssel** ankündigen, mit dem ihr nach Verlust oder Diebstahl des Hauptschlüssels weiter signiert ([Ersatzschlüssel](supervisor-schnittstelle.md#ersatzschlüssel)). Das gilt für Vereine, die euch im Browser eingetragen haben:

1. Erzeugt einen zweiten Ed25519-Schlüssel (`ssh-keygen -t ed25519 -f acme-catalog-ersatz -C "acme catalog ersatz"`) und bewahrt ihn **offline und getrennt** vom Hauptschlüssel auf, etwa auf einem USB-Stick im Tresor. Er wird nur im Ernstfall gebraucht.
2. Kündigt ihn **schon im ersten Katalog** an: Format 2 mit `"replacement_key": "ssh-ed25519 AAAA…"` (nur Typ und Schlüssel aus `acme-catalog-ersatz.pub`, ohne Kommentar). Der Verein merkt sich den ersten Ersatzschlüssel, den er sieht; spätere Kataloge mit dem Hauptschlüssel müssen denselben nennen oder das Feld weglassen. Ein anderer macht den Katalog ungültig. So kann ein Dieb des Hauptschlüssels euren Ersatzschlüssel weder ersetzen noch entfernen. Habt ihr keinen angekündigt, könnte ein Dieb seinen eigenen ankündigen.
3. Im Ernstfall signiert ihr den nächsten Katalog (mit späterem `issued`) mit dem Ersatzschlüssel, für denselben Namensraum `vereinos-catalog-<p>`, und kündigt darin gleich einen neuen Ersatzschlüssel an. Erzeugt dafür einen **neuen** Schlüssel wie in Schritt 1: Den abgelösten Hauptschlüssel als neuen Ersatzschlüssel zu nennen, lehnt VereinOS ab, denn er ist vielleicht gestohlen. Kopiert ihr einen alten Katalog als Vorlage, passt `replacement_key` an. Der Verein nimmt ihn an, der Ersatzschlüssel wird sein Schlüssel für euch, der alte gilt ab da nicht mehr. Alle, die dort Module verwalten, bekommen eine Mitteilung mit dem neuen Fingerabdruck und gleichen ihn auf dem zweiten Weg mit euch ab; nennt ihn also vorher auf eurer Webseite.

Bis Vereine 2026.12.6 haben, schreibt ihr Format 1 und könnt keinen Ersatzschlüssel ankündigen. Bei Vereinen, die euch in `/etc/vereinos/allowed_signers` eingetragen haben, wechselt der Schlüssel nie von selbst: Dort trägt die Administration den Ersatzschlüssel selbst als zweite Zeile für euren Kurznamen ein.

Ohne Ersatzschlüssel gilt der alte Schlüssel bei jedem Verein, bis er das Abo beendet:

- **Verloren** (gelöscht, keine Sicherung): Ihr könnt keine Updates mehr signieren, aber niemand sonst. Das ist ärgerlich, aber nicht eilig.
- **Gestohlen** oder in fremde Hände geraten: Wer den Schlüssel hat, kann allen Vereinen signierte Updates anbieten, bis sie das Abo beenden; installiert wird nur mit Zustimmung im Verein. Hier ist Eile nötig: Habt ihr einen Ersatzschlüssel angekündigt, signiert sofort damit einen neuen Katalog, das schließt den gestohlenen Schlüssel aus. Sonst beenden die Vereine das Abo **sofort** und nehmen bis zum neuen Eintrag keine Updates dieses Anbieters an.

Ohne Ersatzschlüssel in beiden Fällen:

1. Den Vereinen auf dem zweiten Weg Bescheid geben, mit neuer Schlüsselzeile und neuem Fingerabdruck.
2. Jeder Verein beendet das Abo (**Abo beenden** im Reiter **Anbieter**) und trägt denselben Kurznamen mit dem neuen Schlüssel neu ein. Installierte Module bleiben dabei installiert und bei ihrem Kurznamen; nach dem neuen Eintrag bekommen sie wieder Updates.
3. Den ersten Katalog mit dem neuen Schlüssel mit einem `issued` signieren, das später ist als alle bisherigen.

Hört ihr auf, Module anzubieten, sagt es den Vereinen rechtzeitig. Nach dem Ende des Abos laufen eure Module bei ihnen weiter, bekommen aber keine Updates mehr; entfernen können die Vereine sie jederzeit selbst. Lasst die Images so lange abrufbar, wie Vereine sie noch nutzen: Ein Verein, der seinen Server neu aufsetzt, muss sie per Digest erneut ziehen können.
