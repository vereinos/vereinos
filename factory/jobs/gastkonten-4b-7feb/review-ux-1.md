# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/guest-start.tsx` – Lädt `listGuestApps` fehlschlagend (`apps.state === 'error'`), fällt die Seite stillschweigend auf die alte Warteseite (hosts-basiert) zurück, ohne eigenen Fehlertext für die Apps. Das ist spezifikationskonform (AK9: „Kein Modul oder Fehler → bisherige Warteseite“) und für Gäste unschädlich, da sie dort weiterhin eine verständliche Meldung samt „Erneut versuchen“ sehen – kein Handlungsbedarf, nur zur Kenntnis.
2. [niedrig] `web/app/src/pages/guest-sign-out.tsx` – Kein explizites „Abbrechen“ neben „Abmelden“, nur der Link „Zurück zu Mein Gastzugang“ (gleichwertig zu Abbrechen). Für eine geteilte Test-Sitzung bewusst nicht verlinkt/geklickt (siehe Build-Notiz); inhaltlich für echte Gäste unproblematisch, da der Klick bewusst und einzeln erfolgt und der Rücklink klar beschriftet ist.

## Würdigung
- Übergang von der Warteseite ins Modul läuft ohne Zwischenschritt (`location.replace`), bei mehreren Modulen mit sauberer Auswahlliste („Deine Apps“, 48-px-Linkziele, Sortierung nach Namen) – passt zu „ehrenamtlich, selten im System, am Handy“.
- Zustände sauber abgedeckt: laden, Fehler (mit Wiederholen-Knopf), leer („Noch nichts freigegeben …“), ohne Modul, mehrere Module mit/ohne gemerkter Wahl, Abmelden erst nach Klick (kein GET-Abmelden).
- Texte klar, ohne Fachjargon, vollständig über i18n (de/en), konsistente Begriffe zwischen Kern-Oberfläche und `web/topbar` („Mein Gastzugang“, „Abmelden“ identisch benannt und verlinkt).
- Leiste blendet für Gäste korrekt „Verein“, „Verwaltung“ und Zähler aus; Profilmenü zeigt nur die beiden Gast-Einträge statt „Konto und Sicherheit“/„Zum Schreibtisch“.
- Kein neuer Assistent nötig (laut Spec „Kein neuer Assistent“); der bestehende Passkey-Hinweis („Später“) bleibt erhalten und wird bei sofortiger Weiterleitung korrekt nicht mehr angezeigt (`remind && view !== 'opening'`) – entspricht dem im Spec vermerkten „Später“-Punkt für eine künftige Runde.
- Rückgängig/Rückfrage: Abmelden ist absichtlich als eigene Seite mit Klick gestaltet (Sicherheitsgrund, kein GET), keine unnötige zusätzliche Rückfrage.
- 360 px zuerst, Material-3-Tokens, Browserprüfung (`core/gaeste-modul`) deckt hell/dunkel, 360 px/Desktop und axe ab.

Urteil: OK
