# UI-Review Runde 1
## Befunde
1. [niedrig] web/beitraege/src/pages/charges.tsx:~215 – Der Saldo wird nur über Farbe (text-error/text-primary) betont. Das Vorzeichen steht im Text, daher keine Information nur über Farbe. → Kein Handlungsbedarf, optional ein Wort wie „Rest“ ergänzen.
2. [niedrig] web/beitraege/src/pages/reductions.tsx:186 – Das Kontrollkästchen ist 20 px groß, die Zeile ist über das Label aber 48 px hoch und klickbar. → Passt, nur zur Kenntnis.
3. [niedrig] web/beitraege/src/pages/charges.tsx (ChargeTable) – Die Tabelle gilt erst ab 840 px und steckt in overflow-x-auto. Darunter zeigt die Oberfläche Karten (dl, break-words). Auf 360 px gibt es keine Seitenrolle. Finnische Zusammensetzungen und lange Namen brechen in den Karten um. In der Tabelle gibt es keine feste Breite, die das stören würde. → Kein Handlungsbedarf.

Geprüft ohne Beanstandung:
- Material 3: Es gibt keine festen Farben und keine Inline-Styles. Der Test no-fixed-colors läuft mit. Alles läuft über Tokens und Komponenten aus @vereinos/ui. Die einzigen px-Werte stehen in Kommentaren.
- Responsiv: Karten unter 840 px, Tabelle darüber, Knöpfe und Felder mit min-h-12, Navigation als Leiste unten oder Rail links über vos-nav-Insets. Der Body-Abstand folgt dem Muster von imkerei.
- Hell/Dunkel: Nur Tokens, color-scheme "light dark". Die Browserprüfung (20/20 grün, 360 px und Desktop, hell und dunkel, axe) laut build.md deckt das ab.
- Barrierefreiheit: Die Tabelle hat caption (sr-only), th mit scope und Zeilenköpfe. Felder haben Label, Hinweis und Fehler per aria-describedby und aria-invalid. Das native modale dialog mit aria-labelledby setzt den Fokus und schließt per Escape. Der Skip-Link ist sichtbar, wenn er den Fokus hat. Ergebnisse stehen in role=status, Fokusringe sind sichtbar.
- PWA: sw.js ist wie bei imkerei aufgebaut, mit Prefix beitraege-. Es cached nur die Shell, keine API-Antworten und kein Offline-Schreiben (Test sw.test.ts). Die App weist darauf hin, dass sie ohne Netz nicht funktioniert (lib/online.ts). Es gibt keine externen Schriften oder CDNs.
- Sprachen: de und en vorhanden, break-words und min-w-0 in den Karten und Feldern, text-start/text-end ist RTL-sicher. Auch für Zeichen aus anderen Schriften gibt es keine festen Breiten.

Urteil: OK
