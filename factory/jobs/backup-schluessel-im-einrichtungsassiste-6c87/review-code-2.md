# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/app/src/components/wizard-backup.tsx:~64 – `refresh()` nach `onDone` läuft ohne `AbortSignal`; bei Verlassen des Assistenten währenddessen ein setState auf ausgehängter Komponente (harmlos in React 18+) → optional ignorieren.
2. [niedrig] docs/hilfe/de/backup.md – Absatz „Später“ ist lang, die Zeilengrenze 60 (`hilfe_test.go:230`) ist mit genau 60 Zeilen ausgereizt (de und en); jede weitere Ergänzung braucht wieder Zusammenlegung → nur merken.
## Geprüft
- Zustände der Karte loading/missing/ok/noRight/failed vollständig; `unreadable`/`invalid` gelten als failed mit Verweis auf Backup-Seite, 403 und fehlendes Recht führen zu noRight ohne Fehlerseite, `unauthenticated` wird dem Kern überlassen. `onNotNow` schließt nur, kein `dismissReminder()`. Dialoge außerhalb des Formulars (kein Submit-Bubbling). Desktop-Hinweis über `useDesktopOnly`.
- Zusammenlegung „Identität aufbewahren“ und „Jetzt sichern“ inhaltlich unverändert, nur Absätze verbunden; Hilfetext nennt Einrichtungsassistent, Kopieren, Zwischenablage offen, „Jetzt nicht“ im Assistenten.
- Kopier-Hilfe in `lib/clipboard.ts`/`copy-status.tsx` ausgelagert und von `domain-setup` wiederverwendet; keine neue Abhängigkeit.
- Tests und E2E decken die Akzeptanzkriterien 1–8 ab; Doku (Kriterium 10) angepasst.
Urteil: OK
