# UX-Review Runde 2

## Befunde

Die Änderungen dieser Runde betreffen ausschließlich CLI-Hilfetext, Fehlermeldungen von `vos stand`, die Steuerzeichen-Maskierung in der Stand-Datei/Diff-Ausgabe und Dokumentation (`stand.md`, `cli.md`, `rollen.md`, `supervisor.md`, `architektur.md`). Das ist Text für Menschen (Vereinsvorstände/Kassierer, die `vos` am Terminal nutzen), daher betroffen und geprüft.

1. [niedrig] `core/cmd/vos-core/stand_wiring.go` (Platzhalter `"(not a valid URL)"`) – Der Platzhalter steht als Wert im JSON der Stand-Datei und wird so auch in `vos stand show`/`diff`-Ausgaben sichtbar. Für die Zielgruppe (Vorstand vergleicht Test/Produktion) ist unklar, welcher Konfigurationswert gemeint ist, ohne den Pfad (`config.acme_directory_url`) danebenzulesen – das ist aber ohnehin immer mit angegeben, daher kein echtes Verständnisproblem. Für CLI-Texte gilt laut `docs/cli.md` „Die Texte der CLI sind englisch“, also ist Englisch hier konsistent und muss nicht über i18n laufen; nur zur Kenntnis, kein Änderungsbedarf.
2. [niedrig] `docs/rollen.md`/`docs/stand.md` – `core.system.read` zeigt jetzt laut Doku „Zusammen mit `core.roles.read` auch den Stand“, aber eine Rolle mit nur `core.system.read` bekommt am Terminal lediglich die generische Meldung „not allowed: your roles do not permit this; ask an administrator for the right“ (unverändert, aus `client.go`), ohne zu nennen, dass zusätzlich `core.roles.read` fehlt. Für eine ehrenamtliche Kassiererin, die testet, ob ihre Rolle reicht, wäre ein Hinweis auf das zweite benötigte Recht hilfreich. Da die Meldung aber generisch bleibt und konsistent mit allen anderen 403-Fällen von `vos` ist (siehe `docs/cli.md`), ist das eine bestehende Konvention und kein neuer Rückschritt dieser Runde – daher niedrig, kein Pflichtbefund.
3. [niedrig] `core/cmd/vos/main.go` Usage-Text – Zeile zu `vos stand show` erklärt knapp „needs core.system.read and core.roles.read“; das ist präzise und in derselben Tonart wie der Rest der Hilfe. Keine Beanstandung.

Alle Fehlermeldungen (`--out needs a file name`, `exists already; vos stand show does not overwrite files`, `unexpected answer from the core`, `cannot reach vos-supervisor …`, `stand diff: <datei>: not a vereinos-stand/1 file`) sind in der gewohnten, knappen `vos`-Diktion, nennen den betroffenen Wert/die Datei und sagen – soweit möglich – was zu tun ist (z. B. „try again when the supervisor runs“). Die Golden-Datei/Beispielausgabe in `docs/stand.md` ist klar lesbar (`~`/`-`/`+`, Kopfzeile mit Dateinamen). Exit-Codes sind dokumentiert und mit `diff(1)` konsistent, was erfahrenen Admins vertraut ist, aber in `docs/cli.md` zusätzlich ausgeschrieben wird – für Gelegenheitsnutzer ausreichend erklärt.

Keine der Änderungen betrifft die grafische Oberfläche, Assistenten-Flows mit „Später“/„Jetzt nicht“ oder Material-3-Komponenten; es gibt in dieser Runde keine Oberfläche zu diesem Feature (laut Spec bewusst „Später“).

Urteil: OK
