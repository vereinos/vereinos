# Wiki auf GitHub: Quelle in docs/wiki/ und Spiegelung mit scripts/wiki-sync

## Ziel
Vereinsleitungen ohne IT-Kenntnisse finden heute keinen einfachen Einstieg. Die Dokumentation unter `docs/` ist ausführlich und technisch. Danach gibt es im GitHub-Wiki zehn kurze Seiten in einfacher Sprache, die auf `docs/` verweisen. Ihre Quelle liegt geprüft im Repo, und der Maintainer spiegelt sie mit einem Befehl ins Wiki.

## Umfang
- **`docs/wiki/*.md`**: Seiten mit Dateinamen wie im GitHub-Wiki. Deutsch, Du-Ansprache, kurze Sätze wie in `docs/installation.md`. Wörter: Funktion (nicht Rolle), Zugang (nicht Konto), Administration. Links zwischen Wiki-Seiten über den Seitennamen (`[Installation](Installation)`). Links ins Repo immer absolut: `https://github.com/vereinos/vereinos/blob/main/<pfad>` (Ordner: `/tree/main/`). Sonst nur `https://vereinos.org` und `mailto:kontakt@vereinos.org`. Jede Seite: 3–6 Absätze oder Stichpunkte und am Ende „Mehr dazu“ mit Link.
  1. `Home.md`: Was VereinOS in einem Satz ist, für wen es ist (Vereine in Europa, Vereinsleitung ohne IT). Drei Wege: ausprobieren/installieren, verstehen, mitmachen. Link auf vereinos.org und die Seitenliste.
  2. `Was-ist-VereinOS.md`: Plattform im Browser, eigener Server des Vereins, kleiner Kern und Module. Leitplanken in einfachen Worten (stabil, sicher, sparsam mit Daten). Open Source (EUPL-1.2), günstig im Betrieb. Verweis auf `README.md`.
  3. `Installation.md`: Was du brauchst (Debian-13-Server mit 2 GB, eigene Domain). Den Befehl aus `docs/installation.md` „Kurzer Weg“ (als root `… /v2026.12.5/get.sh | sh`) in einem eigenen Block, dazu ein Satz: Als normaler Benutzer endet er auf `| sudo sh`. Was du am Ende siehst (DNS-Einträge, Adresse, Einmal-Code), was du danach im Browser tust. Verweis auf `docs/installation.md`.
  4. `Architektur.md`: Kern, Module als eigene Container, Oberfläche im Browser. Module sprechen nur mit dem Kern. Daten bleiben auf dem eigenen Server. Verweis auf `docs/architektur.md`.
  5. `Funktionen-und-Rechte.md`: Personen bekommen einen Zugang und Funktionen. Funktionen bündeln Rechte. Die Administration vergibt sie im Browser. Verweis auf `docs/rollen.md`.
  6. `Sicherung.md`: Nächtliches, verschlüsseltes Backup, sobald ein Backup-Schlüssel eingerichtet ist (Verwaltung → Backup). Schlüssel sicher und getrennt aufbewahren. Wiederherstellen möglich. Verweis auf `docs/backup.md`.
  7. `Sicherheit-und-Datenschutz.md`: Signierte Releases, kein Dienst als root, Datensparsamkeit, Löschfristen, Auskunft und Export. Sicherheitslücken nach `SECURITY.md` melden. Verweis auf `SECURITY.md` und den Ordner `docs/datenschutz/`.
  8. `Module-und-Store.md`: Module erweitern VereinOS. Die Administration installiert sie im Browser. Anbieter trägt die Administration selbst ein. Fehlerhafte Module lassen sich auf die vorige Version zurückbauen. Verweis auf `docs/module-anbieten.md`.
  9. `Mitmachen.md`: Fehler melden und Ideen über Issues. Übersetzen, Texte prüfen, Code beitragen. Verweis auf `CONTRIBUTING.md`.
  10. `Hilfe-und-Fragen.md`: Erst die Seiten hier und die Hilfe in VereinOS. Dann Issues auf GitHub oder `kontakt@vereinos.org`. Nie Passwörter, Einmal-Codes oder Mitgliederdaten mitschicken.
  - `_Sidebar.md`: Links auf alle zehn Seiten in dieser Reihenfolge.
- **`docs/wiki/wiki_test.go`** (Paket `wiki`, nur Test): Inhaltsprüfung und Test von `wiki-sync` (siehe Akzeptanzkriterien).
- **`scripts/wiki-sync`** (POSIX sh, nur git; der Scan läuft über `scripts/go-run`). Aufruf: `scripts/wiki-sync [--dry-run] [remote]`. Remote: Argument, sonst `VOS_WIKI_REMOTE`, sonst `[geschwärzt]:vereinos/vereinos.wiki.git`. Ein SSH-Host-Alias des Maintainers kommt nicht ins Repo, er gibt ihn als Argument oder Variable mit. Ablauf:
  1. Prüfungen: Aktueller Zweig ist `main`. `git status --porcelain` ist leer, auch ohne unversionierte Dateien. Gibt es `origin/main`, ist es gleich `HEAD`. `scripts/go-run go run ./factory/tools/fab scan docs/wiki` meldet Exit 0.
  2. Das Wiki wird mit `git clone --depth 1` in ein `mktemp -d`-Verzeichnis geholt. `trap` räumt es immer weg.
  3. Spiegeln: Alle `*.md` im Klon löschen, `docs/wiki/*.md` hineinkopieren (keine `.go`-Dateien), dann `git add -A`.
  4. Ohne Änderung: „Wiki ist aktuell“, Exit 0. Sonst zeigt das Skript `git diff --cached --stat` und `--name-status`.
  5. Mit `--dry-run` endet es hier mit Exit 0. Sonst fragt es „Ins Wiki übertragen? [j/N]“. Ist die Eingabe kein Terminal, bricht es ab.
  6. Bei „j“: Commit `Sync wiki from vereinos <kurz-sha>`, dann `git push origin HEAD`.
  - Exit 0: fertig, nichts zu tun oder Trockenlauf. Exit 1: Prüfung oder git gescheitert, abgelehnt. Exit 2: falscher Aufruf.
- **Fehlerfälle** mit klarer Meldung auf stderr (Präfix `wiki-sync:`):
  - nicht auf `main`, ungesicherte Änderungen, `HEAD` ≠ `origin/main`
  - Scan-Treffer: Ausgabe von fab scan durchreichen
  - Klon scheitert: Hinweis, dass das Wiki vielleicht noch nicht angelegt ist, mit Verweis auf `CONTRIBUTING.md` „Wiki pflegen“
  - leerer Remote oder https-Remote mit Zugangsdaten (`https://…@…`): Exit 2, das Skript gibt die Adresse nicht aus
  - `docs/wiki/` fehlt oder hat kein `Home.md`
  - abgelehnte Bestätigung, kein Terminal, Push scheitert
- **`CONTRIBUTING.md`**: neuer Abschnitt „Wiki pflegen“, kurz und aus Sicht der Person am Browser.
  - Einmalig: Repo auf GitHub öffnen → Wiki → „Create the first page“ → beliebigen Text → „Save page“.
  - Dann `scripts/wiki-sync --dry-run` und `scripts/wiki-sync`, jeder Befehl in einem eigenen Block, dazu die erwartete Ausgabe.
  - Hinweis: Seiten nur unter `docs/wiki/` ändern, Änderungen im Wiki-Editor überschreibt die nächste Spiegelung. Beim Release Versionsnummer in `Installation.md` prüfen.
  - Kein eigenes README in `docs/wiki/`, es würde sonst als Wiki-Seite erscheinen.
- **`scripts/check`**: `fab scan docs/wiki` ergänzen, `scripts/wiki-sync` in die shellcheck-Liste aufnehmen. Den Sync-Test ohne lokales Go wie `TestToolsFlow` auf dem Host ausführen (das Go-Image hat weder git noch sh).

## Nicht im Umfang
- Kein Push ins Wiki durch Agenten oder durch die Fabrik. Nur der Maintainer führt `scripts/wiki-sync` ohne `--dry-run` aus.
- Keine Änderungen an bestehenden Dateien unter `docs/`, nur die neuen unter `docs/wiki/`. Keine englischen Wiki-Seiten. Kein CI-Workflow, keine Codeberg-Spiegelung.

## Akzeptanzkriterien
1. `TestWikiPages`: Alle zehn Seiten und `_Sidebar.md` liegen in `docs/wiki/`. Jede `.md` dort ist eine dieser elf Dateien.
2. `TestWikiLinks`: Jeder Link ist ein vorhandener Wiki-Seitenname, `https://github.com/vereinos/vereinos/(blob|tree)/main/<pfad>` mit existierendem `<pfad>` im Repo, eine andere `https://github.com/vereinos/vereinos/…`-Adresse, `https://vereinos.org…` oder `mailto:kontakt@vereinos.org`. Alles andere schlägt fehl.
3. `TestWikiSidebar`: `_Sidebar.md` verlinkt genau die zehn Seiten, jede einmal.
4. `TestWikiForbidden`: kein „codeberg“ (Groß- und Kleinschreibung egal), keine Mailadresse außer `kontakt@vereinos.org`. Außerhalb von Link-Zielen kommen die Wörter Rolle, Konto, Admin nicht vor (dieselben Muster wie `docs/hilfe/vocabulary_test.go`, de).
5. `TestWikiInstallCommand`: Die get.sh-Adresse in `Installation.md` ist dieselbe wie im Abschnitt „Kurzer Weg“ von `docs/installation.md`.
6. `TestWikiSync`: Ohne git oder sh wird der Test übersprungen, unter `scripts/check` auf dem Host schlägt er dann fehl. Aufbau: ein temporäres Repo auf `main` mit Kopie von `wiki-sync`, einem Stub `scripts/go-run` (Exit 0 oder 1) und `docs/wiki/`, dazu ein Bare-Repo als Wiki mit einem ersten `Home.md`.
   - a) `--dry-run` liefert Exit 0, nennt die geänderten Dateien, und das Bare-Repo bleibt unverändert.
   - b) Schmutziger Arbeitsbaum, anderer Zweig oder Stub mit Exit 1 ergibt Exit 1, und nichts wird geklont.
   - c) Leeres oder fehlendes Bare-Repo ergibt Exit 1 mit dem Hinweis auf „Wiki pflegen“.
   - d) Ohne `--dry-run` und mit Eingabe über eine Pipe: Exit 1, das Bare-Repo bleibt unverändert.
   - e) `https://u:p@host/x.git` ergibt Exit 2, und `p` steht nicht in der Ausgabe.
   - f) Zweiter `--dry-run` nach einem manuellen Abgleich: „Wiki ist aktuell“.
7. `./scripts/check` ist grün, auch mit shellcheck und `fab scan docs/wiki`.

## Sicherheit & Datenschutz
- Kein Geheimnis im Skript oder Repo. Der Zugang zum Wiki läuft über den SSH-Schlüssel des Maintainers. Remotes mit Zugangsdaten werden abgelehnt und nie ausgegeben.
- Push nur nach Bestätigung im Terminal. Der Scan vor jedem Lauf ist Pflicht und hat keine Umgehung per Variable.
- Wiki-Seiten ohne private Daten: keine Namen, IPs, lokalen Pfade, Host-Aliase, keine Mailadresse außer `kontakt@vereinos.org`. Das sichern Test und fab scan.
- Temporärer Klon in `mktemp -d`, per `trap` gelöscht. Keine personenbezogenen Daten in der Ausgabe.
- Prüfer: reviewer-security (Skript, Push-Weg), reviewer-code (Skript, Tests), reviewer-ux (Texte für Laien). reviewer-ui nicht, `web/` ist nicht betroffen.

## Vorbild
Stockkarte (Architektur Abschnitt 11, „Wiki-Spiegelung“): Quelle im Repo, Spiegelung ins Wiki-Git per Skript. Wir übernehmen das Muster ohne CI und mit Bestätigung durch den Maintainer.

## Später
- Englische Wiki-Seiten. Prüfung der Wiki-Version im Release-Ablauf (`scripts/release`). Weitere Seiten zu Modulen.
