# UX-Review Runde 2

## Befunde

Nachprüfung der Befunde aus Runde 1 (Commit f508ce1):

1. [mittel, Runde 1] `harvest-wizard.tsx`/`harvest-detail.tsx` – Schnappschuss ohne Netz zeigte „Keine Berechtigung“ bzw. stille Lesefassung. Behoben: `may` (Recht) und `canEdit` (Recht + Netz) sind jetzt getrennt. Ohne Recht weiterhin `ForbiddenPage`; mit Recht, aber nur Schnappschuss, zeigt der Assistent `harvest.offline` („Ernten gehen nur mit Netz.“) mit Knopf „Zum Stand“ statt die Völkerliste zu laden, und die Ernte-Seite zeigt denselben Text über der Lesefassung. Entspricht dem Vorschlag aus Runde 1, Tests dafür vorhanden (`harvest.test.tsx`: Assistent mit Schnappschuss zeigt Netz-Text ohne Senden, Leserolle bleibt `ForbiddenPage`, Ernte-Seite mit Schnappschuss ohne Schreibknöpfe).
2. [niedrig, Runde 1] `apiary-harvests.tsx` – Erinnerung ohne Hinweis auf weitere Entwürfe. Behoben: Zusatztext zählt die übrigen offenen Entwürfe („Dazu N weitere angefangene Ernte(n) …“, korrekt mit `_one`/`_other`) und ein Knopf „Alle angefangenen ansehen“ verlinkt auf die gefilterte Übersicht. Damit ist nachvollziehbar, dass „Jetzt nicht“ funktioniert hat und wohin man für weitere Entwürfe geht.

Zusätzlich in Runde 2 mitbehoben, ohne dass ich es in Runde 1 angemerkt hatte: „(gelöscht)“ läuft jetzt über einen eigenen i18n-Schlüssel `harvest.deletedHive` mit `{{name}}`-Platzhalter statt über Template-String-Zusammensetzung im Code – das ist für i18n robuster (Wortstellung je Sprache frei). `toKg` zählt eine unbekannte Einheit nicht mehr fälschlich als kg.

Nicht übernommen (laut build.md): eigener Ton für „über der Qualitätsgrenze (DIB)“ – war kein Befund von mir in Runde 1 (nur Beobachtung, dass Bedeutung bereits über Symbol + Text steht), zu Recht als optionale Gestaltung eingeordnet, kein UX-Mangel.

Beide offenen Befunde aus Runde 1 sind sachgerecht und mit Tests belegt behoben. Keine neuen Befunde.

Urteil: OK
