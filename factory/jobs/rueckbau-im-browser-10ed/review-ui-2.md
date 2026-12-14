# UI-Review Runde 2

Geprüft: `git diff baa6b2bd..HEAD -- web/` (module-card.tsx, module-rollback.tsx, admin-modules.tsx, Locales de/en, Tests) sowie Browserprüfungen `.cache/browsercheck/20261207T153732Z` (core/modul-rueckbau, 4/4 grün) und `.cache/browsercheck/20261207T153834Z` (core/module-aktionen, 4/4 grün, keine Rückwirkung auf die übrigen Karten). Bildschirmfotos der Karte mit abgebrochenem Update (360 px hell, Desktop dunkel) und des Dialogs „Zurücknehmen“ (360 px dunkel) angesehen.

- Material 3: Der neue Knopf nutzt `Button variant="outline"` mit `wrapButtonClass` und das Lucide-Symbol `Undo2` mit `aria-hidden`. Der Hinweis „Daten zurück“ im Dialog ist neutral über `text-body-medium` gesetzt. Es gibt keine festen Farben und keine Inline-Styles. Der rote Verlust-Kasten und `destructive` gelten jetzt nur noch für echten Datenverlust. Das ist gestalterisch stimmig.
- Responsiv: Auf 360 px bricht der Knopf ohne Überlauf um und ist mindestens 48 px hoch. Die Hilfe steht als eigener Link darunter. Auf dem Desktop bleibt das Kartenraster unverändert.
- Hell/Dunkel: In beiden Themen ist der Kontrast unauffällig, axe ist grün. Die vier „ungeprüft“-Hinweise der Prüfung sind kein Fehler.
- Barrierefreiheit: Der Knopf hat `aria-describedby={titleId}` wie die übrigen Kartenknöpfe. `aria-describedby` des Bestätigungsknopfs verweist auch im Fall „Daten zurück“ auf `ids.loss`, und die id existiert dort. „maybeRunning“ ist reiner Text und vermittelt keine Information nur über Farbe.
- PWA: Es gibt keine externen Ressourcen. Der Knopf navigiert nur innerhalb der App.
- Sprachen: Die neuen Texte stehen in de und en. Die längsten (maybeRunning, erasures) laufen als Fließtext und dürften auch auf Finnisch, Griechisch und Chinesisch umbrechen. Datum und Uhrzeit kommen aus `Intl.DateTimeFormat` in der Sprache der Seite.

## Befunde
1. [niedrig] web/app/src/components/module-card.tsx:223 – Der Kartenknopf heißt „Update zurücknehmen“, öffnet aber nur die Modulseite. Dort muss man denselben Knopf noch einmal drücken. Der Hinweistext direkt darüber erklärt das („das geht auf der Seite des Moduls unter ‚Vorige Version‘“), daher ist das unkritisch. → Optional: Den Fokus nach der Navigation auf den Abschnitt „Vorige Version“ bzw. dessen Knopf setzen oder dorthin scrollen, damit Tastatur- und Screenreader-Nutzer direkt dort landen.

Urteil: OK
