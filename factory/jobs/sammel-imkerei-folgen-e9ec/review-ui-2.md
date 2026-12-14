# UI-Review Runde 2

Geprüfte Änderung: `split-action.tsx` (neue `ConflictReasons`-Liste, `NoticeDialog` mit `lead`), `confirm-dialog.tsx` (neue Eigenschaft `lead` mit `aria-describedby`), Texte `split.undo.reason.*`, `conflictTitle`, `conflictText`, `ownerOnly` (de+en).

## Befunde
1. [niedrig] `split-action.tsx` (ConflictReasons) – Der neue Ableger-Konfliktdialog mit Gründe-Liste wird vom Browserbericht `.cache/browsercheck/20261103T181823Z` nicht durchlaufen (nur `grundablauf`, kein Ableger-Fluss, wie in den Build-Hinweisen vermerkt). Visuell/Kontrast/Fokus der neuen Liste ist damit nicht automatisiert geprüft, nur per Code-Review. → Für eine künftige Runde einen Ableger-Ablauf in `browsercheck` ergänzen, kein Grund für ÄNDERUNGEN in dieser Runde, da Code und Tokens korrekt aussehen.

## Einzelprüfungen
- **Material 3 / Tokens:** `ConflictReasons` nutzt ausschließlich vorhandene Utility-Klassen (`text-body-medium`, `list-disc`, `ps-6`, `break-words`), keine festen Farben oder Inline-Styles. `confirm-dialog.tsx` reicht `lead` nur als zusätzlichen Slot zwischen Titel und Text durch, ohne neue Komponenten oder Farbwerte einzuführen; bestehendes Verhalten ohne `lead` bleibt unverändert. In Ordnung.
- **Responsiv:** Dialogbreite bleibt `w-[min(100%-2rem,28rem)]`, unverändert aus Runde 1; die neue Liste bricht lange Wörter (`break-words`) und zwingt keine feste Breite. Buttons weiterhin über die vorhandene `Button`-Komponente (≥48 px Ziel laut Browserbericht-Hinweis, unverändert zu Runde 1). Kein horizontales Scrollen zu erwarten.
- **Hell/Dunkel:** Keine neuen Farbwerte, Liste erbt `text-on-surface`/Token-Klassen des Dialogs; der Browserbericht zeigt für `grundablauf` in allen vier Projekten (Desktop/Mobil × hell/dunkel) 0 Befunde.
- **Barrierefreiheit:** `aria-describedby` auf `${id}-lead ${id}-text` korrekt gesetzt, wenn `lead` existiert, sonst nur `${id}-text` (keine Regression). `NoticeDialog` ebenso über `describedBy` an `Modal` durchgereicht. Liste ist semantisches `<ul>`/`<li>`, Information steht als Text, nicht nur über Farbe. Fokusführung unverändert (Cancel-Button `autoFocus`, Escape schließt).
- **PWA:** Keine neuen externen Ressourcen oder CDNs.
- **Sprachen:** Neue Texte `split.undo.reason.*`, `conflictTitle`, `conflictText`, `ownerOnly` in de+en vorhanden, de-Sätze mäßig lang, aber als Listenelemente mit `break-words` in einem Dialog mit `max-h`/`overflow-y-auto` (via `Modal`) unkritisch für 360 px.

Urteil: OK
