# UX-Review Runde 1

Geprüft: Diff main...HEAD gegen spec.md und build.md. Gelesen wurden die Dialoge, `role-groups.tsx`, `role-origins.tsx` (Ausschnitt), `admin-group.tsx` (Sperre) und die neuen de-Texte. Die Tests und den Browsercheck habe ich nicht selbst ausgeführt. Ich verlasse mich auf die Angaben in build.md.

## Befunde
1. [niedrig] `role-origins.tsx` / `roles.origins.viaGroupPrefix` – „über Gruppe“ steht als Präfix vor dem Link. Der Satzbau ist damit fest und lässt sich in anderen Sprachen nicht umstellen. → Später den Text als einen Schlüssel mit `<Link>`-Platzhalter (`Trans`) führen.
2. [niedrig] `roles.groups.add*` / `bind` – „Binden“ und „Lösen“ sind Fachwörter für Laien. Die Hilfetexte erklären sie. → Bei Gelegenheit „Zuordnen“ und „Zuordnung entfernen“ prüfen, ein Wort für Oberfläche, Hilfe und CLI.
3. [niedrig] `roles.reach.why` – „Regelgruppe“ ist Vereinsjargon der Oberfläche, wird aber an anderer Stelle (KindChip) schon erklärt. Kein Handlungsbedarf, nur beobachten.
4. [niedrig] Bestätigungsdialog – Beim Binden einer Regelgruppe ohne sensibles Recht erscheint kein Hinweis vorab. Die Reichweite steht erst nach dem Binden in der Liste. Das entspricht der Spec („der Server entscheidet“) und ist akzeptabel. Das Rückgängigmachen ist über „Lösen“ möglich.

Positiv:
- Die Reichweite erscheint in Warnfarbe (`error-container`) mit Warnsymbol, Plural-Text und Nennung der sensiblen Rechte. Der Fokus liegt auf „Abbrechen“. Nach einem neuen 409 springt der Fokus wieder dorthin, damit Enter die neue Zahl nicht ungelesen bestätigt. Der Knopf „Für N Personen freigeben“ nennt die Folge selbst.
- Der Bereich „Gruppen“ ist eingeklappt, zeigt die Zahl schon im Kopf und gehört zu „Alle aufklappen“. Alle Zustände sind bedacht: lädt, Fehler mit „Erneut versuchen“, leer, ohne Leserecht (Hinweis und kein Binden), keine freie Gruppe.
- Die Fehlertexte sagen, was zu tun ist (z. B. `admin_not_allowed`: direkt an Konten vergeben; `tooMany`: zuerst eine Rolle lösen).
- „Warum hat X diese Rolle?“ zeigt „direkt“ und „über Gruppe X“. Ohne `core.groups.read` steht dort nur „über eine Gruppe“ (Datenschutz). Auf der Kontenseite lädt der Aufklapper erst beim Öffnen. Der Entziehen-Dialog sagt, dass die Rolle über die Gruppe bleibt.
- Kritische Aktionen sind am Handy nur dort gesperrt, wo Rechte bewegt werden (Gruppe mit Rolle). Der Hinweis nennt Grund und Weg („nur am Computer“). Umbenennen bleibt frei, und der Hinweis wird nicht pauschal gezeigt.
- Alle Texte laufen über i18n (de, en, Plural), jeder Bereich hat einen Hilfe-Link, und der Transport hat einen eigenen Text für `confirmation_required`.

Urteil: OK
