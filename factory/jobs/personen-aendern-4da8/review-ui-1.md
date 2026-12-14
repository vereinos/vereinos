# UI-Review Runde 1

Statische Prüfung von `pages/person-change.tsx`, `components/person-wizard/step-compare.tsx`, den additiven Props in `step-roles.tsx` (`fixed`, `via`), `step-access.tsx` (`choices`), `step-where.tsx` (`GroupChoice`) und dem Einstieg in `person-access.tsx`. Kein Browserlauf.

Geprüft und in Ordnung:
- Material 3: nur Token-Klassen (`text-*`, `bg-surface-container-low`, `bg-error-container`, `rounded-large`, `accent-primary`), keine festen Farben, keine Inline-Styles. Wiederverwendet werden `Button`, `PageHeading`, `noteClass`, `choiceInputClass`, `cardClass`, `RightsBody`, `StepAccess`, `StepRoles`. `GroupChoice` wurde aus `StepWhere` herausgezogen statt neu gebaut.
- 360 px: Die Vorher/Nachher-Spalten stehen unter `sm` in einer Spalte (`grid-cols-1`). Alle Texte haben `min-w-0` und `wrap-anywhere`. Die Tastenreihen umbrechen (`flex-wrap`, `wrapButtonClass`). Die Karten erben die bestehenden Maße.
- Vorher/Nachher nicht nur über Farbe: „neu“ und „entfällt“ erscheinen als Text-Badge und als Symbol (Plus bzw. Minus, `aria-hidden`). Die Zustände in der Fehlerliste haben Symbol und Text („erledigt“, „fehlgeschlagen“, „offen“).
- Fokus beim Schrittwechsel: `PageHeading key={key}` mountet je Schritt neu und fokussiert die h1. Das gilt auch für die Fertig-Seite. Bei einem Schreibfehler geht der Fokus auf den `role="alert"`-Block (`tabIndex=-1`, sichtbarer Fokusring). Bei fehlender Zugangswahl geht er auf das erste Eingabefeld.
- Fehlertexte: Der Schrittfehler steht in einem dauerhaft vorhandenen `role="alert"`-Element. Der Fehlerblock ist ebenfalls `role="alert"`. Lade- und Speicherstatus nutzen `role="status"`.
- Deaktivierte Karten mit Grund: Feste Rollen (letzte Administration, fehlende Rechte, mehrfach vergeben) und Gruppenrollen sind angehakt und deaktiviert. Der Grund steht sichtbar auf der Karte und hängt über `aria-describedby` am Kontrollkästchen. Die Rollenname-Deckkraft 38 % gilt nicht für gewählte oder Gruppenrollen, der Text bleibt also lesbar.
- Selbst-Entzug: Das Häkchen hat ein echtes `label`. Der Abschicken-Knopf ist bis dahin `aria-disabled` und verweist per `aria-describedby` auf den Hinweis. Er bleibt fokussierbar.
- Lange Namen und Übersetzungen: `wrap-anywhere` an Namen, Gruppen, Rollen, Abteilungen und Titeln. Die Badges brechen inline mit um.
- Hell/Dunkel: nur Rollen-Token-Paare (`error-container`/`on-error-container`, `secondary-container`/`on-secondary-container`), das Kontrastpaar ist also durch das Design-System abgedeckt.
- PWA: keine externen Ressourcen. Ladefehler hat „Erneut versuchen“. Ein Netzfehler beim Speichern ergibt eine Fehlermeldung statt eines stillen Fehlschlags.

## Befunde
1. [niedrig] web/app/src/components/person-wizard/step-compare.tsx:26 – Die Spalten „Vorher“/„Nachher“ sind nur `<p>`-Titel vor einer `<ul>`. Screenreader-Nutzer hören die Listen ohne Namen. → `<ul aria-labelledby>` mit ID am Titel (`useId`) oder `aria-label` setzen.
2. [niedrig] web/app/src/components/person-wizard/step-compare.tsx:117 – Der Selbst-Entzug-Block ist kein `role="group"`. Das Häkchen hängt nicht per `aria-describedby` an der Warnung (`personChange.own.text`). → `role="group"` mit `aria-labelledby` bzw. `aria-describedby` am Kontrollkästchen ergänzen.
3. [niedrig] web/app/src/components/person-wizard/step-roles.tsx:~119 – Bei Gruppenrollen (`viaOnly`) steht nur „über Gruppe X“. Dass sie sich hier nicht abwählen lassen, steht nicht ausdrücklich da. → Kurzer Zusatz im `personChange.roles.via`-Text („in der Gruppe ändern“).
4. [niedrig] web/app/src/pages/person-change.tsx:635 – Der Link „Abteilung ändern“ verlässt den Assistenten, ohne den Entwurf zu sichern. Die Eingaben dieses Durchgangs gehen verloren. → Entweder Entwurf vor dem Wechsel schreiben (`writeChangeDraft`) oder den Hinweistext entsprechend ergänzen.
5. [niedrig] web/app/src/components/person-wizard/step-compare.tsx:98 – Die Abschnittsüberschrift `h2` hat kein `wrap-anywhere`. Bei sehr langen Wörtern (Finnisch) und 360 px könnte sie überlaufen. → `wrap-anywhere` ergänzen.

Urteil: OK
