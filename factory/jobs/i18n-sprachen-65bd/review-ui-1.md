# UI-Review Runde 1

Die Änderung betrifft die Oberfläche: `OFFERED` ersetzt `LANGUAGES` in der Sprachauswahl (`settings-menu.tsx`, `club-wizard.tsx`), Nachlade-Logik in `main.tsx`/`settings-context.tsx` und die Sprachknöpfe in `help.tsx` (Fokus-Erhalt über Container statt Einzel-Ref). Es werden keine neuen Komponenten gebaut, sondern bestehende Muster (Radio-`fieldset`/`legend`, `Button`-Komponente) wiederverwendet.

## Befunde

1. [niedrig] `web/app/src/components/settings-menu.tsx:21`, `web/app/src/pages/club-wizard.tsx:42` – `optionClass` hat keine feste Breite, kein `truncate`/`overflow-hidden`, `min-h-12` (48 px) bleibt erhalten; das Layout verträgt also auch lange Texte (fi/de) oder andere Schriften. Aktuell zeigt die Auswahl nur `OFFERED = ['de','en']`, daher hat die Browserprüfung dieses Verhalten nicht mit langen Strings durchgespielt. Sobald weitere Sprachen zu `OFFERED` hinzukommen, lohnt ein gezielter Blick auf die Radio-Liste bei 360 px (viele Zeilen) und auf `help.tsx`s Sprachknopf-Zeile (`flex flex-wrap items-center gap-x-4`) mit mehr als zwei Einträgen. Kein Blocker für diesen Job, da `OFFERED` laut Spec erst ab ausreichender Abdeckung wächst.
2. [niedrig] `web/app/src/pages/help.tsx:116-123` – Der Fokus-Erhalt läuft jetzt über `languageButtons.current?.contains(document.activeElement)` auf einem `<span className="contents">`; funktional unauffällig, aber bei künftig mehr als zwei Sprachknöpfen in dieser Zeile sollte erneut geprüft werden, dass `display: contents` den Tab-Fokus und die Lesereihenfolge für Screenreader nicht verändert (optisch unverändert, nur als Hinweis für die nächste Erweiterung).

Keine Befunde zu festen Farben/Inline-Styles, Tokens, Kontrast, Tastaturbedienung oder PWA/CDN – die Änderung nutzt ausschließlich vorhandene Tokens/Komponenten und lädt keine externen Ressourcen. Die Browserprüfung (`--core`, 32/32 grün, hell/dunkel, 360 px/Desktop) deckt die unveränderten Sichtbarkeits- und Kontrastaspekte ab; echte Platzhaltersprachen (`{}`-Dateien) ändern derzeit nichts am sichtbaren Text, sodass ein Layoutbruch durch lange Übersetzungen erst relevant wird, wenn künftige Jobs `OFFERED` erweitern oder Texte eintragen.

Urteil: OK
