# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Nachladen (`web/app/src/i18n.ts`): `import.meta.glob` über das feste Muster `./locales/*.json` ohne de/en. Die Lader-Tabelle entsteht beim Bauen. `loadLanguage` schlägt nur in `LOADERS[lng]` nach, und `lng` ist immer ein geprüfter `Language`-Wert. Kein Pfad und kein `import()` mit Werten aus Eingaben. Fehlt ein Lader, kehrt die Funktion ohne Aktion zurück.
- localStorage (`lib/settings.ts`): Die gespeicherte Sprache gilt nur, wenn sie in `OFFERED` steht, sonst wird neu erkannt. Kaputtes JSON fällt über `catch` auf die Erkennung zurück. Die Sprache geht weiter nicht an den Server.
- Werte an den Kern: `help.ts`, `mail.ts` und `admin-mail.tsx` schicken über `sourceLanguage()` nur noch `de`/`en` als `lang=` an den Kern, nie einen freien Code.
- HTML-Ausgabe: Im Diff gibt es kein `dangerouslySetInnerHTML`, `<Trans>` oder `innerHTML` mit Übersetzungstexten. Übersetzungen erscheinen auch nicht in `href`/`src`/`style`. Das einzige `dangerouslySetInnerHTML` (`pages/help.tsx:136`) gibt wie bisher HTML des Kerns aus, keine Übersetzung. `escapeValue: false` bleibt damit vertretbar. `interpolation.skipOnVariables` steht in i18next standardmäßig auf true, also wertet i18next `$t(...)` in Variablenwerten nicht aus.
- Prototype Pollution: Ein Schlüssel wie `__proto__` in einer Zielsprache scheitert in `i18ncheck` als „key not in en“. Zusätzlich schützt `deepExtend` in i18next.
- `scripts/i18ncheck`: nur Standardbibliothek. Liest nur `*.json` im angegebenen Ordner, Sprachcodes kommen aus einer festen Liste, nur Strings und Objekte sind erlaubt, Daten nach dem Objekt werden abgelehnt. Kein Shell- oder Netzzugriff. Die Tests laufen grün (`go test ./scripts/i18ncheck/`).
- `scripts/check`: Der neue Schritt nimmt einen festen Pfad ohne Variablen und nichts aus der Umgebung.
- CSP: Kern und Server setzen `default-src 'self'`. Nachgeladene Chunks kommen vom selben Ursprung, die CSP bleibt unverändert und braucht keine Lockerung.
- Lieferkette (CRA): keine neue Abhängigkeit. Laut Weblate-Anleitung schreibt Weblate nur über Pull Requests auf den Branch `weblate`, nie direkt auf `main`. Ein Mensch prüft, `./scripts/check` muss grün sein. Die Lizenz der Übersetzungen ist EUPL-1.2.
- DSGVO: keine neuen personenbezogenen Daten, keine Logs, keine Server-Speicherung.
- Härtung, Zugriff, Modulgrenzen: Server, Header, Container, API und Module bleiben unverändert.

Urteil: OK
