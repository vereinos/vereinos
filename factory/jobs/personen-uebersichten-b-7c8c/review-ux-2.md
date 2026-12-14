# UX-Review Runde 2

Geprüft: Diff main...HEAD (Commit b9bb374de), de.json/en.json, Hilfeseiten de/en. Nicht im Browser gelaufen.

## Stand der Befunde aus Runde 1
1. Jargon „Vorlage“: behoben. `createsRole`, `noTemplate`, `templateError` und die Hilfe `abteilungen` sagen jetzt, was passiert und was zu tun ist („VereinOS legt sie beim ersten Ernennen von selbst an“, „Lege sie unter ‚Funktionen‘ an oder bitte die Administration darum“). Kein Treffer mehr für „Vorlage“.
2. „Nicht übernommen“: behoben. `ruleGroup` und `groupReason.rule` sagen „füllt sich von selbst (etwa alle über 65). Du musst nichts tun.“ `viaGroup`, `notOffered`, `duplicate` nennen jeweils den nächsten Schritt.
3. `noAccess`: behoben. „Hat noch keinen Zugang und kann deshalb nicht leiten. Richte zuerst den Zugang ein …“, Link „Zugang einrichten“, bei gesperrtem Zugang „Zugang freigeben“.
4. Verbinden/Trennen: behoben. „Verbinden“ und „Trennen“ einheitlich (auch in der Hilfe), Wirkung mit Zahl der Betroffenen (`reachRole_*`), Trennen-Text lesbar („… außer sie haben sie noch auf anderem Weg“).
5. Hilfe de und en sind angepasst (Trennen/Verbinden, Zugang einrichten, Abteilungsleitung).

## Befunde
1. [niedrig] `personCopy.reason.scopeMismatch` – „hier gibt es sie nur für den ganzen Verein (oder umgekehrt)“ ist noch etwas sperrig. → Kürzer: „Die Funktion passt hier nicht zum Bereich (Verein oder Abteilung). Vergib sie später auf der Personenseite.“
2. [niedrig] `bind.noCandidates` – Grund für die Administration steht jetzt da, der Fall „du darfst sie nicht vergeben“ fehlt noch. → Ergänzen oder bewusst lassen.
3. [niedrig] `personCopy.applied` – weiterhin kein „Zurücksetzen“-Knopf, nur Hinweis zum Abwählen. Nicht blockierend.
4. [niedrig] Handy bei 360 px (lange „Leitung: …“-Zeilen) weiterhin nur per Browsercheck zu bestätigen.

Die Vereinsleitung wird nirgends mehr mit Fachbegriffen allein gelassen; Wortschatz Funktion / Zugang / Administration / Verbinden / Trennen ist einheitlich.

Urteil: OK
