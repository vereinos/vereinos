# UI-Review Runde 3
## Befunde
Geprüft wurde Commit 6cf5471 (`web/app/src/components/push.tsx`, dazugehörige `locales/{de,en}.json`, Testdatei). Die Änderung erweitert nur den bestehenden Absatz `notifications.push.dialog.service` im Zustimmungsdialog um Text und verknüpft ihn per `aria-describedby` mit dem Knopf „Erlauben“/„Noch einmal versuchen“ (`useId()`). Keine neuen Komponenten, keine Layout-Änderung, keine Inline-Styles oder feste Farben – der Absatz nutzt weiterhin `text-body-medium`, der Knopf `Button`/`wrapButtonClass` wie vorher.

- Material 3 / Tokens: unauffällig, nur bestehende Klassen weiterverwendet.
- Responsiv: Der Absatztext ist länger geworden (de: ~400 statt ~200 Zeichen), bleibt aber ein normaler, umbrechender `<p>`-Text ohne feste Breite/Höhe; `Dialog` und der Knopfbereich (`flex flex-wrap`) sind unverändert. Der konkrete Dialog bei 360 px wurde in diesem Durchlauf des Browserchecks nicht gesondert als Screenshot erfasst (die geprüften Seiten sind `anmelden, loeschungen, meine-daten, mitglieder, rollen, schreibtisch, verarbeitungsverzeichnis`; der Benachrichtigungsdialog ist keine davon), die vitest-Prüfung `push.test.tsx` bestätigt aber Reihenfolge und Zuordnung der Texte. Kein Befund, da reiner Fließtext in einer schon geprüften Dialogstruktur.
- Hell/Dunkel: keine neuen Farbwerte, der Text läuft über dieselben Tokens wie die Nachbarabsätze.
- Barrierefreiheit: Die neue `aria-describedby`-Verknüpfung ist ein Gewinn (Screenreader liest den Drittland-Hinweis vor dem Einwilligungs-Klick zusammen mit dem Knopf vor); laut `push.test.tsx` steht der Hinweis im DOM auch vor dem Knopf (visuelle Reihenfolge = Vorlesereihenfolge). Keine Information nur über Farbe.
- PWA: keine externen Ressourcen, keine CDN-Schriften.
- Sprachen: de- und en-Text wurden beide angepasst und sind inhaltlich sowie strukturell gleich lang; lange Wörter („Angemessenheitsbeschluss“) stehen in einem normal umbrechenden Absatz, kein Risiko für das Layout.

Urteil: OK
