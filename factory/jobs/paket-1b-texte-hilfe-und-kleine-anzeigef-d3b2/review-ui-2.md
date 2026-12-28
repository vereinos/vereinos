# UI-Review Runde 2

Grundlage: Diff `8182d6939..a1e488336` (web, docs/hilfe), `build.md` und eine Stichprobe der erneuerten Bilder (Updates Desktop und 360 px, Hinzufügen 360 px, Hilfe zum Einladen und zu Helfern 360 px). Keine eigenen Browserläufe; axe, Seitenrolle und Hell/Dunkel stützen sich auf `browsercheck --core` Lauf 3 laut `build.md` (Läufe 1 und 2 rot wegen „disk I/O error“ im Kern, nicht wegen der Oberfläche).

Aus Runde 1:
- Befund 1 (Kennung statt Name in „Hinzufügen“): behoben, "Imkerei 2027.4.0". Module eines anderen Herausgebers behalten richtigerweise die Kennung.
- Befund 2 (Link in jeder Karte): behoben, der Link steht einmal unter der Liste.

In Ordnung:
- Nur Tokens und vorhandene Komponenten, keine festen Farben oder Inline-Styles.
- Karte und Link bei 360 px und am Desktop sauber umbrochen und linksbündig; lange Namen durch `wrap-anywhere` abgedeckt.
- Die längeren Hilfeschritte brechen bei 360 px ohne sichtbare Seitenrolle um.

## Befunde
1. [niedrig] web/app/src/components/module-updates.tsx:71 – Im Reiter "Updates" stehen "So aktualisierst du VereinOS" und "Mehr zum Aktualisieren" direkt untereinander mit gleichem Symbol; welcher wohin führt, ist kaum zu unterscheiden. → Bei Gelegenheit den allgemeinen Link eindeutiger benennen oder deutlicher absetzen (Folgezeile reicht).

Urteil: OK
