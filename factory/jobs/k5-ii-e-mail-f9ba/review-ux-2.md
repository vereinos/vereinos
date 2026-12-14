# UX-Review Runde 2
Geprüft: Commit 777a5fdf, nur Texte für Menschen (CLI-Meldungen, Hilfe, Hilfeseiten rundmail de/en). Der Ablauf `core/posteingang` ist ein Browsertest ohne neue Texte.

## Befunde
1. [niedrig] `core/cmd/vos/main.go` (Hilfe) – Der Rat „Text aus Datei statt `-`, wenn `--yes` gilt“ steht nur in den Hilfeseiten, nicht in der Kurzhilfe. → Bei Gelegenheit einen Halbsatz ergänzen („with --yes read the text from a file, not -“).
2. [niedrig] `docs/hilfe/de/rundmail.md` – „Exit-Code 2“ ist Fachjargon, passt aber in den Abschnitt „Auf der Kommandozeile“ für Terminal-Nutzer. → Kein Handlungsbedarf.
3. [niedrig] `core/cmd/vos/mail.go` – Die Meldung bei unbekanntem Postfachzustand sagt, wo man nachsehen soll („Administration → Club → Email“). Sie nennt keine Ursache. Das ist bei einem unbekannten Wert vertretbar. → Kein Handlungsbedarf.

Positiv: „Email“ entspricht jetzt dem Menüpunkt der englischen Oberfläche. Die Fehlermeldungen sagen, was zu tun ist. Die Hilfe trennt klar zwischen „ohne --yes: nichts gesendet, Exit 2“ und „--dry-run: nur Zahlen, Exit 0“. Die de- und en-Hilfeseiten sind inhaltsgleich. Die Zustände nicht eingerichtet, Passwort fehlt und unbekannt sind bedacht und getestet.

Urteil: OK
