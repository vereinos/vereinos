# UX-Review Runde 4

Geprüft: `docs/installation.md`, Abschnitt „So geht es mit 2026.12.4“ (Zeilen 25 bis 75), aus Sicht einer Vereinsleitung ohne IT-Kenntnisse. Gelesen: `review-ux-3.md`, `build.md` (Runde 4). Nichts ausgeführt, nichts geändert.

## Stand der Befunde aus Runde 3

- Befund 1 (Block vorher nicht änderbar): behoben. 2a (eine Zeile) und 2b (Block ohne `domain`-Zeile) sind klar getrennt, 2b sagt „in derselben Sitzung“. Die Abbruchmeldung nennt den Weg („Gib zuerst eine Zeile domain=deine-domain.de ein …, drück Enter und füge den Block dann noch einmal ein“). Der Abbruch passiert vor `mkdir`, also bleibt kein Ordner zurück und das erneute Einfügen klappt.
- Befund 2 (SSH): behoben. Beispiel `ssh root@203.0.113.10`, „statt … die Adresse aus Willkommens-Mail oder Kundenbereich“, Hinweis bei gesperrtem root.
- Befund 3 und 4 (Reihenfolge): behoben. „am Stück einfügen“ steht vor dem Block, der Docker-Absatz direkt danach, „Nur installieren?“ direkt darunter.

## Befunde

1. [mittel] Schritt 2a – Wer die Beispielzeile unverändert einfügt (`domain=verein.example`), kommt durch alle Prüfungen: Der Block fängt nur „nicht gesetzt“ und `DEINE-DOMAIN.TLD` ab. Der Text sagt zwar „das Beispiel ist keine echte Adresse“, aber das ist genau die Zeile, die man kopiert, und sie lässt sich ohne Nachdenken einfügen. Folge: Installation mit falscher Domain, die Zertifikate scheitern später, und die Vereinsleitung versteht nicht warum. → Im Block `verein.example` zusätzlich in die Abbruchprüfung aufnehmen (dieselbe Meldung), oder als Beispiel wieder einen eindeutigen Platzhalter nehmen, den der Block abfängt (`domain=DEINE-DOMAIN.TLD` hinter dem Satz „ersetzen“). Dann stimmt auch der Test in `guide_test.go` (er prüft derzeit `verein.example` als erfolgreichen Fall und müsste angepasst werden).

2. [niedrig] Schritt 2b, arm64 – „Auf arm64-Servern vorher auch `arch=arm64` eingeben“: Woran man arm64 erkennt, steht nur als Kommentar im Block (`dpkg --print-architecture`), also erst nach dem Lesen des Absatzes. Wer es nicht weiß, nimmt amd64 (richtig für die meisten) oder rät. Kommt jemand mit arm64 falsch hin, scheitert der Download (404) nach `mkdir`; beim erneuten Einfügen steht dann `File exists`, und der Hinweis dazu (`rm -r vereinos-2026.12.4`) steht nur weit unten in „Warum so genau“ und im Docker-Absatz. → Im 2b-Absatz einen Satz: „Ob der Server arm64 ist, steht beim Anbieter (meist ‚ARM‘ im Tarifnamen); die meisten sind amd64.“ und: „Bricht der Block mit `File exists` ab, erst `rm -r vereinos-2026.12.4` eingeben, dann den Block noch einmal einfügen.“

3. [niedrig] Schritt 2a – „Domain“ wird nicht erklärt: Ohne `https://` und ohne `www.`, nur z. B. `verein.example`. Wer `https://…` einträgt, bekommt erst spät einen Fehler von `install.sh`. → Halbsatz „nur der Name, ohne `https://`“.

4. [niedrig] SSH-Absatz (Zeile 27) – ein einziger langer Satzblock mit Verweis auf „Ohne Domain“, `adduser verein sudo` und `sudo` davor. Für den Normalfall (Konsole des Anbieters mit Einfügen, oder root per SSH) stimmt alles, aber der Ausnahmefall ist für Laien schwer zu folgen. → In zwei Absätze teilen: Normalfall, dann „Lässt der Server root nicht herein“. Kein Muss.

5. [niedrig] Docker-Absatz – inhaltlich gut. Der Rückweg nach „n“ (`rm -r …`, Block erneut einfügen) funktioniert, denn `domain` bleibt in der Sitzung gesetzt und das Arbeitsverzeichnis wechselt nicht (`cd` steht in der Klammer). Kein Handlungsbedarf.

## Würde jemand falsch abbiegen?

- Block ohne 2a einfügen: nein, sauber abgefangen, Meldung sagt was zu tun ist.
- Domain-Zeile weglassen, weil „ohne Domain“: nein, `domain=` ist erklärt.
- Beispiel-Domain unverändert: ja (Befund 1).
- arm64: selten, dann mit Folgeproblem (Befund 2).
- Reihenfolge Docker-Absatz / „Nur installieren?“: passt.

Urteil: ÄNDERUNGEN
