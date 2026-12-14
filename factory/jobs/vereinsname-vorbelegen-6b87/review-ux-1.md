# UX-Review Runde 1
## Befunde
1. [niedrig] setup.club.prefilled – Der Hinweis sagt nicht, dass der Name beim Klick auf „Weiter“ gespeichert wird (steht nur in der Hilfe). Eine Schatzmeisterin versteht „abgleichen“, aber nicht sicher, dass Weiterklicken ohne Prüfung speichert. Wortlaut ist freigegeben, daher nur Merkposten → bei Gelegenheit „Mit „Weiter“ wird er gespeichert.“ ergänzen.
2. [niedrig] settings.club.coreNameDiffers – Bei exaktem Vergleich löst auch „e.V.“ gegenüber „e. V.“ den Hinweis aus (Screenshot 04/09 zeigt genau diesen Fall). Der Text sagt nicht, dass bei reiner Schreibweise nichts zu tun ist, und der Hinweis bleibt dauerhaft stehen. Er ist sachlich, nicht rot, und verlangt keine Handlung, wirkt aber für Ungeübte wie eine Aufgabe → später prüfen: Vergleich ohne Leerzeichen/Punkte/Groß-/Kleinschreibung oder Satz „Stimmt das so, ist nichts zu tun.“
3. [niedrig] de/en-Gleichlauf – de „Vereinsverwaltung“, en „club settings“; Letzteres kollidiert mit dem Modul-Menü „Settings“ → in en „club administration“ (wie die Oberfläche des Kerns heißt) verwenden. Gilt auch für docs/hilfe/en/spenden.md („club settings of VereinOS“).
4. [niedrig] Screenshots – Keiner der Screenshots zeigt den Zustand „vorbelegt“ (Assistent, Name leer, Hinweis „Aus der Vereinsverwaltung übernommen“); 09 zeigt den Abweichungshinweis im Assistenten bei bereits gespeichertem Namen. Die Vorbelegung ist visuell nicht belegt → Shot ergänzen.

## Bewertung
- Ablauf: Name steht schon da, Hinweis direkt unter dem Feld, „Später“/„Jetzt nicht“ unverändert (Assistent-Komponente nicht angefasst). Stimmig.
- „vorbelegt“-Hinweis verschwindet, sobald der Text vom übernommenen Namen abweicht: logisch (der Name ist dann bewusst eingegeben), kein Verlust. Kommt der Wert per Tippen zurück, erscheint er wieder – harmlos. Eine spät eintreffende Antwort überschreibt nie Eingaben (Code prüft doppelt).
- Abweichung überschreibt nichts, Entwurf bleibt unberührt. Gut.
- Doku de/en: zwei neue Sätze verständlich, gleichlaufend, keine Tippfehler gefunden.
- Mobil (360 px) gut lesbar, kein Umbruchproblem, Hinweis in Hilfetext-Stil.

Urteil: OK
