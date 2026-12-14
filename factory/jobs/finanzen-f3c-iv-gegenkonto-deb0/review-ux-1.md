# UX-Review Runde 1
Geprüft: Diff web/ und docs/hilfe/, Screenshot desktop-hell 04-lea-umbuchungen-auf-der-eigenen-kasse (Tabelle). Der mobile Screenshot 04 zeigt nur den Kopf des Kassenbuchs, nicht die Buchungskarten; die Kartenansicht ist nur durch den vitest-Test belegt.

## Befunde
1. [niedrig] ledger.reversePairForeign – Der Satz ist verständlich und mit rund 95 Zeichen in der Tabelle zweizeilig, ohne die Zeile zu sprengen. Er tritt aber bei jeder Umbuchung von der Hauptkasse auf. "Gegenbuchung" ist Fachwort und wird an der Zeile nicht erklärt; erst die Hilfe tut das. → Kürzere Fassung erwägen, etwa: "Diese Umbuchung kann nur der Kassenwart stornieren." Die Erklärung (andere Kasse, nicht deine) bleibt in der Hilfe hinter "Warum?".
2. [niedrig] Entlastung fehlt – Weder an der Buchung noch in der Hilfe steht, dass die Kassiererin nichts falsch gemacht hat. Der Satz klingt nach "du darfst nicht", nicht nach "das liegt an der Konstruktion einer Umbuchung". → In der Hilfe ein Satz: "Das liegt nicht an dir: Die Umbuchung berührt eine Kasse, für die du nicht zuständig bist." Vor dem Satz "Du müsstest sonst auf einer fremden Kasse buchen" einfügen.
3. [niedrig] Hilfe, nächster Schritt – "Sag dem Kassenwart Bescheid, welche Buchung falsch ist" ist gut, aber nicht konkret. → Ergänzen: "Nenn ihm die Belegnummer (z. B. L2-2026-0001) und was falsch ist." Dazu ein Hinweis, dass du bis dahin nichts weiter tun musst.
4. [niedrig] "Warum?"-Link – Mehrfach auf einer Seite mit gleichem Namen; Screenreader und Tastaturnutzer können die Links nicht unterscheiden. → aria-label mit Belegnummer, etwa "Warum? (Buchung {{number}})".
5. [niedrig] Hilfe, letzter Absatz ("Hat sich deine Rolle gerade geändert …") – Randfall, für Ehrenamtliche eher verwirrend, da der Dialog den Hinweis ja nicht mehr hat (pairScoped entfernt). Der Absatz widerspricht dem Hinweis im Job, dass der Dialog-Hinweis entfernt ist. → Prüfen, ob es diesen Dialogtext noch gibt (Server-Fehlermeldung); wenn nicht, Absatz streichen oder genauer fassen.
6. [niedrig] Zustände – Fehlendes pair_account_id gilt als fremd (fail closed): richtig, die Kassiererin sieht dann den Hinweis statt eines Knopfes, der scheitern würde. i18n de+en vorhanden, Texte stimmen überein, Tests für Tabelle und Karten, mit und ohne Buchen-Recht. Keine Lücke.

Beantwortung der Fragen: Satz verständlich, Länge vertretbar (Befund 1 ist Feinschliff). Hilfe erklärt Warum und nächsten Schritt, aber nicht die Entlastung (Befund 2) und keine Belegnummer (Befund 3).
Urteil: OK
