# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rechte auf dem Server: `GET/PUT /api/users/keeper-profile` sowie `…/medicine-records/{year}/print|csv` laufen über `apiRight(RightRecords, …)` (`modules/imkerei/internal/api/server.go:252-256`). `MedicineRecordsPage`/`KeeperProfilePage` blenden ohne `imkerei.nachweise.drucken` nur aus (`ForbiddenPage`) und rufen dann nichts ab. Ein 403 des Servers landet in `ErrorView`.
- IDOR: `api.keeperProfile`/`saveKeeperProfile` nutzen feste Pfade ohne Personen- oder Vereins-Parameter. Der Server nimmt `owner_sub` aus der Sitzung, die UI bietet keinen Parameter für eine andere Person an.
- Links: `href` ist ein fester Pfad auf derselben Origin, `year` kommt nur aus `recordYears()` (Zahl, `Number(e.target.value)`), es gibt also keine Pfad- oder URL-Injection. Die Druckansicht hat `target="_blank" rel="noopener"`, CSV hat `download`. Der Server setzt `Content-Disposition: attachment` und `nosniff`. Der Service Worker beantwortet beide Pfade nicht (`sw.test.ts`), deshalb wird nichts davon auf dem Gerät gecacht.
- Betriebsdaten nicht auf dem Gerät: `useKeeperProfile` mit `gcTime: 0`, kein Persister im QueryClient. `lib/offline.ts` (Snapshots) und `drafts.ts` erfassen `keeper-profile` nicht. Das Formular ist ohne Entwurf und ohne Warteschlange, `useSaveKeeperProfile` ruft direkt `request` auf. Ohne Netz ist „Speichern“ aus und die Abfrage `enabled: false`. Ein Test liest IndexedDB und `localStorage` und findet dort keine Werte.
- Fehlermeldungen: `MutationError`/`ErrorView` zeigen nur i18n-Texte nach Status, keine Serverantwort und keine Eingabewerte. Im Diff gibt es weder `console` noch Logging.
- Eingaben: Die zod-Prüfung spiegelt `keeperValue` (Codepoints, Steuerzeichen) und ist nur Komfort, maßgeblich ist der Server. Werte werden als React-Text gerendert (`whitespace-pre-line`), es gibt kein `dangerouslySetInnerHTML`. `autoComplete="off"` an allen Feldern.
- Schreiben: `PUT` über den vorhandenen `request` (JSON, gleiche Origin), also mit demselben CSRF-Schutz wie die übrigen schreibenden Aufrufe.
- DSGVO: Die Löschung durch Leeren aller Feldern bzw. über `/vos/erase` steht unverändert im Backend. Neue Datenarten kommen nicht hinzu.
- `scripts/browsercheck`: Das zusätzliche Recht `imkerei.nachweise.drucken` gilt nur für die Testperson der lokalen Browserprüfung und steht in `provides.rights` des Moduls. Produktivrechte ändern sich dadurch nicht. Die E2E-Daten (`bestandsbuch.spec.ts`) sind fiktiv.
- Lieferkette: keine neuen Abhängigkeiten (lucide-react, zod, react-hook-form waren schon da).
- Modulgrenzen: nur Endpunkte des eigenen Moduls, kein Go-Code, keine Kern-Pakete.
Urteil: OK
