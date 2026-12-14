# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (alles bestanden)
## Befunde
1. [niedrig] web/app/src/components/person-access.tsx (`useEffect(() => onNoAccess?.(none) …)`) – Beim Aushängen der Komponente wird `noAccess` der Seite nicht zurückgesetzt. Folgenlos, weil `PersonAccess` und `MemberGroupsSection` zusammen auf derselben Seite stehen und der Zustand bei Mitgliedswechsel neu geladen wird → kein Handlungsbedarf.
2. [niedrig] web/app/src/lib/person-rights.ts `hasLeft` – nutzt die Gerätezeit (`today()`), der Kern die Serverzeit. Nur Anzeige, im Build vermerkt → keine Änderung nötig.

## Bewertung
- Runde-1-Befunde: Code 1 (RegExp im E2E) durch `toContainText` behoben. Security 1 (gesperrt/ausgetreten) behoben: gesperrt zeigt nur den Satz und lädt keinen Katalog, ausgetreten rechnet Geltungsbereichs-Funktionen nicht ein (`left ? [] : scoped`), Markierung am Chip, Tests ergänzt (`hasLeft` tabellengetrieben). UI 1 bis 3 und 5 behoben (`max-w-full`, `wrap-anywhere`, 48-px-Trefferfläche, `role="status"`-Container, `ul/li`). UX 1 bis 10 in de/en und Hilfe umgesetzt. UX 11 und 12 begründet nicht umgesetzt (Spec verlangt den Namen; Anker gehört zu W1d), vertretbar.
- `onNoAccess`: korrekt getrennt von `onAccount` (`none` nur bei geladenem Zustand ohne Konto, also nicht bei „verborgen“ oder Fehler). Der Wirkungssatz erscheint so nur, wenn sicher kein Zugang besteht. Einfacher Callback, keine Abstraktion zu viel.
- Gruppen-Dialog: Fehlerzustand und „Erneut versuchen“ über `attempt` im Hook; `catch` prüft `signal.aborted`, Abbruch bei Wechsel sauber, kein Speicherleck. Der Container `role="status"` ist immer vorhanden und blendet sich per `empty:hidden` aus. Plural-Schlüssel `needsAccess_one/_other` in de und en vorhanden.
- Abweichung „Zugang: keiner“ statt „Kein Zugang“ sowie „Zugänge sperren und löschen“ statt Einladen: begründet und stimmig mit Rechtekatalog.
- Tests decken die neuen Verhalten ab (Erklärung, gesperrt, ausgetreten, Wirkungssatz ohne Zugang, Ladefehler mit Wiederholen). Playwright und browsercheck weiter nicht gelaufen (Docker nötig), das gilt für diese Runde nicht als Befund.
- Hilfe de/en passt zu den sichtbaren Wörtern.

Urteil: OK
