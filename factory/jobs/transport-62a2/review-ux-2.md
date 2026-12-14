# UX-Review Runde 2

## Befunde

1. [niedrig] `core_update`-Zeile (`core/cmd/vos/stand.go: stepLines`, Golden/`docs/stand.md`) – Die Beschreibung ist jetzt eine sehr lange, verschachtelte Zeile („… Download vereinos_<version>_<arch>.deb (<arch>: amd64 oder arm64) mit SHA256SUMS und SHA256SUMS.sig, prüfen mit ssh-keygen -Y verify und sha256sum -c wie in docs/installation.md#update, dann installieren:“), die auf einem Handy-Terminal mehrfach umbricht und drei verschiedene Dinge in einem Satz verlangt (laden, prüfen, installieren). Das ist inhaltlich korrekt und schließt die Sicherheitslücke aus Runde 1, bleibt für einen ehrenamtlichen Admin unter Zeitdruck aber schwerer zu scannen als die übrigen, kurzen Schritt-Zeilen.
   → Freiwillig für eine spätere Runde: den Text auf zwei Zeilen aufteilen (Beschreibung kurz halten, Lade-/Prüf-Hinweis als zweite, mit „Hinweis:“ eingeleitete Zeile vor dem Befehl), damit der Schritt beim Überfliegen genauso leicht erfassbar bleibt wie `backup`, `module_update` usw. Kein Grund für ÄNDERUNGEN in dieser Runde, da keine Fehlinformation vorliegt.

2. [niedrig] `verify`-Schritt – Die Nummerierung „1) … 2) … 3) …“ in der Zeile ist eine klare Verbesserung gegenüber Runde 1. Da Handlung 1 (Stand speichern) und Handlung 2 (Plan erneut prüfen) jeweils einen eigenen, vom Nutzer auszuführenden CLI-Aufruf bedeuten, aber nur Handlung 3 (`vos-supervisor list`) als fertiger Befehl folgt, könnte jemand den Eindruck gewinnen, nur der letzte Punkt sei „der eigentliche Befehl“ und die ersten zwei seien optional. `docs/stand.md` erklärt das in der Tabelle inzwischen gut ausführlich, die CLI-Ausgabe selbst bleibt knapper.
   → Freiwillig: in der CLI-Zeile könnte „(zwei eigene Befehle, siehe oben)“ o. Ä. ergänzt werden. Kein Grund für ÄNDERUNGEN, da die Doku die Lücke bereits schließt und die CLI ohnehin auf knappe Zeilen setzt.

## Unauffällig
- Beide Befunde aus Runde 1 sind sachlich korrekt behoben: Der `core_update`-Befehl installiert nicht mehr aus einem nicht existierenden APT-Repository ohne Signaturprüfung, sondern nennt das echte, in `docs/installation.md#update` beschriebene Verfahren (laden, mit `ssh-keygen -Y verify`/`sha256sum -c` prüfen, dann `apt-get install ./<paket>.deb`). Ein Admin, der den Plan kopiert, bekommt jetzt keinen scheinbar fertigen, aber unsicheren/funktionslosen Befehl mehr vorgesetzt.
- `<arch>` bleibt bewusst ein Platzhalter statt geraten zu werden – das verhindert, dass ein blind kopierter Befehl auf der falschen Architektur läuft, und ist nachvollziehbar erklärt.
- Der Test prüft jetzt explizit, dass „apt install vereinos=“ nirgends mehr in der Ausgabe erscheint – schützt gegen ein Zurückrutschen in Runde 3+.
- `verify` ist jetzt klar als Abfolge von Handlungen erkennbar (vorher wirkte es wie ein einzelner Hinweis neben einem Befehl).
- Doku (`docs/stand.md`) und CLI-Ausgabe verwenden weiterhin dieselben Begriffe; keine neue i18n-Fläche, da CLI-Texte wie bisher englisch bleiben.
- Kein Assistent/„Später“/„Jetzt nicht“ nötig, reine CLI-Änderung ohne Oberfläche (wie Runde 1 festgestellt, weiterhin gültig).

Urteil: OK
