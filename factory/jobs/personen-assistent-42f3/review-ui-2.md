# UI-Review Runde 2

Statische Prüfung, kein Browserlauf. Geprüft: `pages/person-wizard.tsx`, `components/person-wizard/step-access.tsx`, `step-roles.tsx`, `step-where.tsx`, `components/text-field.tsx`, Texte in `de.json` und `en.json`.

## Behobene Befunde aus Runde 1
- Befund 1 (Weiter ohne Wahl): behoben. `validate()` setzt `personWizard.access.choose` als `stepError` (Live-Region `role="alert"`) und fokussiert das erste aktive Radio `input[name="access"]`. Zusätzlich gibt es `aria-disabled:opacity-38` und einen Hinweis (`chooseHint`, per `aria-describedby` verbunden), solange nichts gewählt ist. Die Texte gibt es in de und en.
- Befund 2 (Fehlerliste): behoben. Der ganze Block `data-wizard-failure` hat `role="alert"` und `tabIndex={-1}`. Der Fokus wird über `focusFailure` gesetzt, und ein sichtbarer Fokusring ist vorhanden. Die Liste nennt erledigt, fehlgeschlagen und offen in Text plus Icon, nicht nur über Farbe.
- Befund 3 (Keine besondere Funktion): behoben. Der Eintrag ist jetzt ein Radio, das beim Wählen einer Funktion abwählt. Das Verhalten passt zur Semantik.
- Befund 6 (Ladefehler Schritt 2): behoben. `loadFailed` zeigt „konnte nicht geladen werden“ mit Wiederholen-Knopf. Der Text „noch keine Abteilungen“ erscheint nur, wenn das Laden nicht fehlgeschlagen ist.

## Neue E-Mail-Karte (Schritt Zugang)
- Label: `TextField` mit sichtbarem `<label htmlFor>` und Hinweistext. Die Texte gibt es in de und en.
- Pflichtfeld: `required` ist gesetzt, das Formular hat `noValidate`. `checkEmail()` prüft auf leer und auf ungültig. Der Fehlertext steht am Feld, es hat `aria-invalid` und `aria-describedby` (Fehler ersetzt den Hinweis). Der Fokus geht über `focusRequest` auf das erste `aria-invalid`-Feld.
- Größe: `min-h-14` (56 px), also mindestens 48 px. Es gibt einen Fokusring (`focus-visible:outline-2`). Der Fehler wird zusätzlich durch Text angezeigt, nicht nur durch Farbe.
- `type="email"`, `inputMode="email"`, `autoComplete="off"` und `maxLength=254` sind passend. Es gibt nur Tokens, keine festen Farben und keine Inline-Styles.
- Der Fehlertext erscheint nach dem Absenden. Er wird über `aria-describedby` am Feld vorgelesen, aber nicht zusätzlich als eigene Live-Region angesagt. Das ist wegen des Fokussprungs ausreichend.

## Befunde
1. [niedrig] web/app/src/components/person-wizard/step-access.tsx:71 – Das Pflichtfeld hat keine sichtbare Pflichtmarkierung. Das Label sagt nur „E-Mail-Adresse“, das Pflichtsein folgt aus der Karte und dem Fehlertext. Das ist akzeptabel, weil das Feld nur erscheint, wenn die Einladung per E-Mail gewählt ist. → Optional „(erforderlich)“ im Hinweistext ergänzen.
2. [niedrig] web/app/src/pages/person-wizard.tsx:554 – Die doppelte Ansage des Schritts (Live-Region plus Fokus auf die h1) aus Runde 1 ist unverändert. Das ist kein Blocker.
3. [niedrig] Der Passkey-Dialog und die Kontrastwerte bleiben dem Browsercheck vorbehalten, weil statisch nicht prüfbar.

Urteil: OK
