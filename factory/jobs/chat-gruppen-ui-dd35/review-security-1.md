# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: Die Oberfläche blendet nur aus (`leads()` in `web/chat/src/components/group-info.tsx`). Der Server ist unverändert und prüft selbst: `mayLead` (Leitung, sonst `ErrForbidden`) in `UpdateGroup`/`AddMember`/`RemoveMember` für fremde Personen, `notRoleBound` beim Hinzufügen und Entfernen, Mitgliedschaft über `membership` (`modules/chat/internal/store/conversations.go:318-399`). `403 forbidden` lädt die Liste neu, `404` vergisst die Gruppe. Damit erzeugt das Ausblenden in der Oberfläche keinen IDOR.
- Rollengruppen: Die Oberfläche zeigt dort keine Aktionen (`leads` verlangt `role === null`, die Hinzufügen-Seite leitet zurück). Der Server antwortet ohnehin `409 role_bound`.
- XSS: Gruppenname, Beschreibung und Personennamen werden nur als React-Text bzw. in `aria-label` ausgegeben. Kein `dangerouslySetInnerHTML`, keine neuen `href` aus Daten. `escapeValue: false` in i18n ist unschädlich, weil React die interpolierten Namen beim Rendern escapt. Der Dialog setzt Titel und Text als Textknoten.
- Pfad-Injection: `removeMember` kodiert das Subject mit `encodeURIComponent`. `id` ist eine Zahl, `addMember` schickt das Subject im JSON-Körper.
- Datensparsamkeit: Verzeichnis, Auswahl und Entwurf liegen nur im React- bzw. Store-Zustand. Im Diff gibt es keinen neuen Zugriff auf `localStorage` oder `sessionStorage` (`renew.ts` war schon vorher da und betrifft das nicht). Neue Datenarten oder Löschfristen kommen nicht hinzu.
- Datenschutz-Doku: `docs/datenschutz/chat.md` hat jetzt einen Absatz „Gruppen von Hand“. Er nennt den Verlauf für neue Mitglieder, das Löschen beim Verlassen des letzten Mitglieds und dass alles nur im Arbeitsspeicher liegt.
- Verlauf-Hinweis: `newGroup.hint` steht auf `/neu/gruppe` und auf `/c/:id/info/neu`. Der Dialog nennt das Löschen der Gruppe, wenn man das letzte Mitglied ist.
- Modulgrenzen: Kern, `web/ui` und Imkerei sind nicht geändert, `ConfirmDialog` ist im Chat nachgebaut. Es gibt keine neuen Rechte im Manifest, nur die Version ist auf 2026.11.4 gestiegen.
- Geheimnisse und Logs: Im Diff stehen keine Schlüssel, und es gibt kein `console.*` mit Personendaten. Der E2E-Ablauf nutzt die vorhandenen Testkonten.
- Lieferkette: keine neuen Abhängigkeiten (lucide-Symbole kommen aus dem vorhandenen Paket).
Urteil: OK
