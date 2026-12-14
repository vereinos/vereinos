# UI-Review Runde 2
Geprüft: Commit b09f997 (Hinweis „writeLater“ im Vergabe-Dialog, gekürzte Abteilungsliste, gemeinsamer Regel-Text, Kachel im App-Raster).

## Befunde
1. [niedrig] web/app/src/components/account-roles.tsx:681 – Der Hinweis nutzt nur Token-Klassen (text-body-small, text-on-surface-variant), `role="note"`, keine festen Farben, keine Inline-Styles; Text bricht im Fluss um, kein Überlauf bei 360 px → kein Handlungsbedarf.
2. [niedrig] web/app/src/pages/members.tsx:200 – Gekürzte Liste per `Intl.ListFormat` mit Pluralschlüssel `members.scope.more_one/_other` (de, en vorhanden); höchstens drei Namen plus „N weitere“, das beugt langen Zeilen vor; Container ist ein Fließtext-Block, bricht um → OK.
3. [niedrig] web/app/src/lib/roles.ts:493 und role-scoped.tsx:102 – Regel-Text ist ein langer Satz, hängt per Leerzeichen an die bestehende Meldung an. Bei Finnisch/Griechisch nur Umbruch im Absatz, keine feste Breite → kein Handlungsbedarf. Hinweis: Fehlermeldungen im Vergabe-Dialog und Editor werden dadurch länger; sie stehen in Absätzen/Meldungsflächen ohne Höhenbegrenzung (nicht geändert).
4. [niedrig] Die Kachel „Verwaltung“ im App-Raster entsteht im Kern (topbar.go) und nutzt die vorhandene Kachel-Komponente; keine neue Oberfläche. Der Browser-Flow klickt sie per Rolle/Name (Dialog → Link), also über Tastatur und Accessibility-Tree erreichbar.
5. [niedrig] Informationen nur als Text, nicht nur über Farbe; kein neues Bedienelement, daher keine Touch-Ziel- oder Fokus-Änderungen. Keine externen Ressourcen. Offline: `Notices` fragt ohne Recht nicht mehr an und fällt bei Fehler still weg → unverändert robust.

Alle neuen Texte laufen über i18n (de + en vorhanden).

Urteil: OK
