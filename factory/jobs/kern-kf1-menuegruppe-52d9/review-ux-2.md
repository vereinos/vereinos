# UX-Review Runde 2
## Befunde
1. [niedrig] web/topbar/src/nav.ts, 360 px – Der Gruppenname steht nur im `aria-label`. Sehende Nutzer am Handy erfahren ihn nur aus der Kopfzeile („Finanzen“, die Seite ist dort sichtbar). Das ist vertretbar, weil die Kopfzeile den Namen trägt. → Kein Handlungsbedarf.
2. [niedrig] Rail ab 600 px – Das längste Label („Kassenbericht“) füllt die 80-px-Rail fast bis zum Rand (Desktop-Screenshot). Bestand, durch den Gruppentitel nicht verschärft. → Beobachten, wenn längere Seitenlabels hinzukommen.
3. [niedrig] Layoutsprung (UX 6 aus Runde 1) – Begründung im Build nachvollziehbar (Seitenabstand steht mit dem ersten eigenen Kind, nur die Einträge ordnen sich einmal neu) und in `sdk/nav.md` beschrieben. → Akzeptiert.
4. [niedrig] Browsercheck-Lauf – Der neueste Ordner `20261126T123513Z` ist der `--core`-Lauf und enthält keine Menü-Screenshots. Bewertet wurden die Screenshots des Modul-Laufs `20261126T122507Z` (sdk/group, desktop hell/dunkel, mobile hell); sie zeigen das Menü mit Gruppentitel und Selbstmarkierung.

## Prüfung der mittleren Befunde aus Runde 1
- Befund 1 (aktive Seite und Gruppenname): behoben. Das Menü markiert die Seite der aktuellen Adresse selbst (Screenshot „Gruppenseite ohne eigenen Link“: Kassenbericht ist markiert, obwohl kein eigenes Kind es meldet). „Finanzen“ steht ab 600 px über der Rail, bei 360 px im `aria-label`. `sdk/nav.md` hält die Pflicht fest.
- Befund 2 (Sackgasse): behoben. Pflicht und Checkliste stehen in `sdk/nav.md` und `sdk/topbar.md`, dazu `console.warn` bei fehlendem `<vos-nav group>`. Die Gruppenkachel erscheint erst ab zwei sichtbaren Modulen, damit auch Konten mit nur einem Modul dieses Modul unter dem eigenen Namen finden (Runde-1-Befund 3 mitbehoben). Dass `vos module validate` das nicht prüft, ist plausibel begründet (es sieht die Oberfläche nicht).

## UI
- Gruppenname über der Rail: Token `on-surface-variant`, 0.75rem, Gewicht 500, zentriert, mit Umbruch (`overflow-wrap: anywhere`). Es sind nur Tokens im Einsatz, keine festen Farben.
- Kontrast: Im hellen und im dunklen Theme ist der Titel lesbar, er ist dezent und klar kleiner als die Einträge. Er wirkt nicht wie ein Link. Die aktive Pille bleibt der einzige Akzent.
- Überlauf: Keiner sichtbar. „Finanzen“ passt mit Abstand in die Rail. Längere Namen brechen um.
- 360 px: Vier Einträge in der Leiste unten ohne Verlust, die aktive Seite ist hervorgehoben, Texte werden nicht abgeschnitten.

Urteil: OK
