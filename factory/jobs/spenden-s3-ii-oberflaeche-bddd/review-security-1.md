# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Diff `main...HEAD`: nur Oberfläche (`web/spenden`), e2e, Hilfe, README/Manifest-Version, `hilfe_test.go`. `modules/spenden/internal` unverändert, kein Go-Code, keine Migration, kein neuer Endpunkt.
- Freitexte der Sachspende (Bezeichnung, Alter, Zustand, Notiz) liegen nur im React-State `Draft` von `donation-dialog.tsx`. Beim Öffnen setzt `fresh()` den Entwurf zurück, beim Schließen und nach Erfolg leert `create.reset()` die Mutation samt Variablen. Es gibt keine Query-Parameter, kein `navigate`, kein `localStorage`/`sessionStorage` und kein `setQueryData` (grep über den Diff ergab keinen Treffer). Nach dem Speichern landet die Antwort durch Invalidierung von `keys.donations` im Query-Cache, wie die Spec es vorsieht. Der Service Worker cacht `/api` weiterhin nicht (README, bestehender Test).
- Keine `console.*`-Ausgaben, kein `dangerouslySetInnerHTML`. Bezeichnungen werden über i18next/JSX als Text gerendert (escaped). `line-clamp`/`break-words` verhindern nur Layoutbrüche.
- „Sache: <Bezeichnung>“ in Liste, Karte und Ausstell-Dialog stammt aus `GET /api/donations`. Der Server liefert das Feld laut S3-i-Vertrag entschlüsselt an `spenden.lesen` (Kassenwart, Vorstand, `spenden-lesen`). Die Oberfläche erweitert diesen Kreis nicht. Bei `in_kind: null` (kein Schlüssel, Storno) zeigt sie „Angaben gesperrt“ per `?? t('inKind.locked')`, ohne Absturz.
- Rechte: Erfassen und Ausstellen bleiben serverseitig an `spenden.verwalten` bzw. `spenden.bestaetigen` gebunden. Der Ausschluss von Sachspenden in `canProve`/`openYears` ist nur Komfort, der Server antwortet ohnehin mit `409 not_money` und filtert den Lauf. `kind: "SINGLE_IN_KIND"` ist ein Hinweis, den der Server gegen die Art der Zuwendung prüft (Fake-Server bildet das nach).
- Eingaben: `maxLength` und Prüfung mit `validText` passen zu den Server-Limits (300/50/100/200). Die Prüfung „Wert über dem Kaufpreis“ läuft clientseitig nur vorab, maßgeblich bleibt `400 value_above_cost` vom Server. `ApiError.detail.field` wird nur als Schlüssel in der festen Tabelle `SERVER_FIELDS` nachgeschlagen, unbekannte Werte fallen auf den generischen Alert zurück.
- Fehlermeldungen: Serverfehler erscheinen nur als übersetzte Codes, nicht als Rohtexte.
- e2e-Helfer `confirmRestore`: Das zusätzliche `page.reload()` im Lock `restoreTurn` macht den Restore-Zustand nur frisch lesbar. Die Bestätigung braucht weiterhin den Dialog mit Pflichtfeld, an Rechten und Ablauf ändert sich nichts. Die Testdaten in `sachspende.spec.ts` sind synthetisch.
- Hilfeseiten und HelpLink (`/hilfe/spenden-sachspende`): statischer, interner Link, keine Daten.
- Lieferkette: keine neuen Abhängigkeiten (`package.json`/Lockfile unverändert).
- DSGVO: Es entsteht keine neue Datenart. Frist, Export und Löschung sind durch S3-i abgedeckt. Kein KI-Aufruf.
Urteil: OK
