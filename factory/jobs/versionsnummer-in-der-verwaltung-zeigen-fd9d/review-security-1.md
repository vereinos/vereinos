# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Informationsabfluss: Quelle ist nur `GET /vos/health`, das schon heute ohne Anmeldung `{"status":"ok","version":…}` liefert (`core/internal/server/server.go:111`). Kein neuer Endpunkt, kein Go geändert, `/api/v1/system/health` wird nicht benutzt. Die Version wird nur innerhalb der Verwaltung (`isAdminPath`) und auf `/verwaltung/verein` gezeigt, also nicht öffentlicher als bisher.
- XSS: Die Version wird über i18n eingesetzt (`escapeValue: false`, `web/app/src/i18n.ts:71`), aber nur als React-Textknoten (`<p>`, `<span>`) bzw. als `aria-label` und Tooltip-Text gerendert. React maskiert beides. Kein `dangerouslySetInnerHTML`, kein `Trans` mit Markup, kein Link und kein `href` aus dem Wert. `fetchHealth` nimmt den Wert nur an, wenn er ein String ist.
- Zwischenspeicher: Die Version liegt nur in einer Modulvariablen (`known`) im Speicher der Seite, nichts in `localStorage` oder `sessionStorage`. Ein Fehler wird nicht gespeichert. Nach einem Neuladen wird neu abgefragt. Am HTTP-Caching ändert sich nichts.
- Einmaliger Abruf: Die Anfrage läuft über ein gemeinsames `pending`-Promise und `known` (`web/app/src/lib/core-version.ts`). Rail und Seite Verein lösen zusammen einen Abruf aus, der Test dafür ist in `admin-club.test.tsx` (AK 7). Im Mitgliederbereich gibt es keinen Abruf. Zeitlimit: 10 s aus `fetchHealth`. Bei Fehlern wird nicht ständig neu abgefragt, sondern erst beim nächsten Mount.
- Zugriff und Modulgrenzen: kein Rechtewechsel, keine neue Serverlogik. Module sind nicht betroffen.
- DSGVO: keine personenbezogenen Daten, nichts protokolliert.
- Lieferkette: keine neue Abhängigkeit (`lucide-react` `Info` ist schon da, keine Änderung an `package.json` oder an der Lockdatei).
- Härtung: Fehlertext ohne Interna (Status und Antwort von `/vos/health` werden nicht angezeigt). Kein Inline-Skript oder -Stil, der die CSP verletzen würde (laut Build war die Browserprüfung mit CSP grün).
Urteil: OK
