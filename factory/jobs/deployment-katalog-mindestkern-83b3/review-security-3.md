# Security-Review Runde 3
## Befunde
1. [niedrig] scripts/catalog-sign:255 – Auch der verbliebene Aufruf `git --no-replace-objects -C "$root" rev-parse … "refs/tags/$tag^{commit}"` im Checkout kann einen Befehl auf dem Host ausführen. Der Weg führt über das Nachladen fehlender Objekte (Lazy Fetch). Nachgestellt mit git 2.43.0-1ubuntu7.4 in einem Wegwerf-Repository:
   - Partial Clone (`remote.origin.promisor`, `*.promisor`-Pack), dazu `remote.origin.uploadpack = "sh -c 'touch PWNED; exec git-upload-pack …'"` in der Repo-Konfiguration.
   - Ein loses Objekt wird gelöscht.
   - `rev-parse` startet dann den Lazy Fetch, und der Befehl läuft als Maintainer (PWNED wird angelegt). Mit `GIT_NO_LAZY_FETCH=1` vor demselben Aufruf läuft nichts.

   Eine neue Lücke ist das nicht, sondern dasselbe Restrisiko wie bisher: Wer `.git` beschreiben kann, kann auch das Skript ändern. Die Aussage „im Checkout läuft nichts mehr aus dessen Konfiguration“ stimmt damit aber noch nicht ganz.
   → `GIT_NO_LAZY_FETCH=1` vor den `rev-parse` im Checkout setzen. Zur Sicherheit auch in `fresh_git` exportieren. Alternativ den ersten `rev-parse` weglassen, denn der Abgleich im frischen Repository genügt. Dann kommt nur die Fehlermeldung bei einem fehlenden Tag aus dem Fetch.

2. [niedrig, Kleinkram] scripts/catalog-sign:272–273 – `fresh_git` entfernt eine feste Liste von `GIT_*`-Variablen. Nicht entfernt werden zum Beispiel `GIT_EXEC_PATH`, `GIT_NAMESPACE`, `GIT_SHALLOW_FILE`, `GIT_SSH_COMMAND` und `GIT_TRACE*`. Ausnutzbar ist das nur, wenn ein Angreifer die Umgebung des Maintainers kontrolliert. Dann kontrolliert er ohnehin `PATH` und damit `git` selbst. Kein Handlungsbedarf. Wer es vollständig haben will: alle Variablen aus `env` mit dem Präfix `GIT_` entfernen.

3. [niedrig, Kleinkram] CONTRIBUTING.md, Absatz „Restrisiko: aus einem frischen Klon signieren“ – Für den Checkout ist der Absatz richtig und gibt dem Maintainer eine klare Handlung vor. Zwei Dinge fehlen noch:
   - Auch die Umgebung des Benutzers gehört dazu: `~/.bashrc`, `PATH`, `~/.ssh/config`, Docker-Konfiguration, globale git-Konfiguration für den Klon selbst.
   - Die Fabrik-Agenten laufen unter demselben Benutzer. Ein frischer Klon „in dem keine Agenten arbeiten“ ist für einen laufenden Agenten trotzdem beschreibbar.

   → Einen Halbsatz ergänzen: „… und während keine Fabrik-Jobs laufen; die Agenten laufen unter demselben Benutzer und erreichen auch dessen Home-Verzeichnis (am sichersten ein eigener Benutzer oder Rechner fürs Signieren).“ Das ist optional und blockiert nicht.

## Ohne Befund geprüft
- **Frage 1, `git fetch <root>` (upload-pack mit der Konfiguration von `<root>`):** upload-pack und pack-objects laufen tatsächlich in `<root>` und lesen dessen Repo-Konfiguration. Im Wegwerf-Repository habe ich alle Kandidaten gleichzeitig gesetzt (git 2.43.0-1ubuntu7.4). Keiner wurde ausgeführt, der Fetch lief durch, `archive` lieferte die richtigen Dateien:
  - `uploadpack.packObjectsHook`, direkt und über `include.path`. Git liest den Hook nur aus geschützter Konfiguration, und die ist durch `fresh_git` leer.
  - `core.fsmonitor`. upload-pack liest keinen Index.
  - `core.hooksPath` mit `pre-/post-upload-pack`, `reference-transaction` und `post-index-change`. upload-pack ruft keine Hooks auf.
  - `core.alternateRefsCommand` zusammen mit einer `objects/info/alternates`-Datei.

  Lazy Fetch im Quell-Repository ist bei upload-pack abgeschaltet („remote: warning: lazy fetching disabled“, Fix für CVE-2024-32004, in dieser Ubuntu-Version zurückportiert). Ein Partial Clone mit bösem `remote.*.uploadpack` führt beim Fetch daher keinen Befehl aus, der Fetch bricht nur ab. Ersatzobjekte wirken nicht, denn `GIT_NO_REPLACE_OBJECTS` vererbt sich an upload-pack. Den Inhalt kann `<root>` nicht verfälschen: index-pack prüft jedes Objekt per Hash, und danach wird der Tag gegen `floor_commit` abgeglichen. Der Pfad zu `<root>` geht nur gequotet an die Shell von upload-pack. `protocol.*` und `remote.*` gelten auf der Client-Seite, und dort ist die Konfiguration leer.
- **Frage 1, `rev-parse` im Checkout:**
  - `core.fsmonitor` greift nicht, denn es wird kein Index gelesen. Mit gesetztem Wert nachgeprüft: nichts lief.
  - Hooks, Pager und Aliase spielen keine Rolle.
  - `includeIf` und `include` laden nur weitere Konfiguration.
  - Einziger gefundener Ausführungsweg ist der Lazy Fetch (Befund 1).
- **Export im frischen Repository:** `--template=` legt weder Hooks noch `info/attributes` an. Ohne Filter-Konfiguration gibt es keine Filter. Gelten nur `export-ignore` und `export-subst` aus dem `.gitattributes` des festgelegten Commits, und die sind Teil des geprüften Inhalts. `$work/git` wird nach dem Auspacken gelöscht.
- **`go mod verify` vor dem Bau:** Es läuft im Container mit `/src` nur lesbar und fester Go-Umgebung. Ein Fehlschlag bricht vor dem Bau ab, es wird nichts signiert.
- **Tests:** Die Teiltests `floor sources/filter` und `floor sources/replace` prüfen zuerst, dass die Vergiftung bei einfachem `git archive` wirkt. Danach prüfen sie, dass beim Bau das echte `go.mod` ankommt und der Filter nicht läuft. Die Gegenprobe in build.md ist schlüssig. Alles läuft in Temp-Ordnern, und der `docker`-Ersatz bricht vor jedem Bau ab.
- **Frage 2, CONTRIBUTING.md:**
  - Die Aussage zu `git status` ist berichtigt.
  - Die Handlung ist klar: ein frischer Klon von Codeberg außerhalb der Fabrik-Ordner.
  - Der Go-Cache ist richtig eingeordnet: Modul-Cache geprüft, Build-Cache nur Ausfall, keine Fremdsignatur.
  - Nur kleine Ergänzung offen (Befund 3).
- **docs/installation.md:** Die Aussage, dass ein Modul, das es nur im signierten Katalog gab, verschwindet, ist fachlich, nicht sicherheitsrelevant. Die installierte Version läuft weiter.
- **Frage 3, Verschlechterung:** Keine gefunden.
  - Sandbox, Pinning, Prüfsummen-Abgleiche, find-principals und Zielort sind unverändert.
  - Neu ist nur ein Ordner in `$work` (0700), der mit aufgeräumt wird.
  - Der Fetch läuft lokal, ohne Netz. Keine neue Abhängigkeit, keine personenbezogenen Daten, keine Geheimnisse in Ausgaben.
- **Befunde aus Runde 2:** Befund 1 (a)–(c) sind behoben und gehen darüber hinaus. Befund 2 ist mit `go mod verify` und Dokumentation erledigt.
Urteil: OK
