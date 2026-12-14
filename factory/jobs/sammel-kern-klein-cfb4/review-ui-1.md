# UI-Review Runde 1

## Befunde
Keine.

Geprüfter UI-Teil (Umfang 2 der Spec): `web/app/src/components/member-form.tsx`, `web/app/src/pages/member-edit.tsx`, `web/app/src/pages/member-edit.test.tsx`. Die Änderung ist rein auf Zustand/Logik beschränkt (`hasAccount: boolean | undefined`), es gibt keine neue Markup-, Farb- oder Token-Nutzung – `Button` und `CancelLeaveDialog` werden unverändert wiederverwendet, keine Inline-Styles, keine neuen i18n-Schlüssel.

- Knopf „Austritt zurücknehmen“ ist während des Ladens `aria-disabled` (kein `disabled`), bleibt also für Tastatur/Screenreader ansprechbar, lenkt aber keine Aktion aus – entspricht der Vorgabe „kein Fokusverlust“. Test belegt, dass der Fokus auf dem Knopf bleibt, wenn während des Ladens geklickt wird.
- Rückfrage nennt nach Laden mit Konto den Konto-Satz (`cancelTextAccount`), bei `hidden`/Fehler den neutralen Text ohne „Konto“ – Information ist nicht nur über Farbe codiert, sondern über Text.
- `aria-disabled` statt `disabled` ändert die Tab-Reihenfolge nicht; Knopf bleibt fokussierbar, Status wird nur per Attribut vermittelt (kein reiner Farbhinweis).
- Laut Bericht `.cache/browsercheck/20261109T092618Z`: 32/32 grün (hell/dunkel, 360 px/Desktop). Die vorhandenen Hinweise (axe „color-contrast ungeprüft“ für das Benachrichtigungs-Badge, Zielgröße „Zum Inhalt springen“-Link und Checkbox < 48 px) betreffen andere, von diesem Job nicht angefasste Stellen (Skip-Link, Profil-Checkbox) und treten unabhängig vom hier geprüften Mitglieder-Formular auf `core/mitglieder` und `core/anmelden` auf – kein neuer Befund durch diese Änderung.
- Keine festen Farbwerte, kein CDN/Web-Font, keine Offline-Relevanz durch diese Änderung (kein zusätzlicher Netzwerkzugriff, lädt wie bisher `core.accounts.read`-Daten).

Urteil: OK
