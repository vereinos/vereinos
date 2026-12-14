# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Go-Tests, Manifeste, Typen und vitest der Oberfläche; kein Zeitüberschreitungs-Wiederholen nötig)

Geprüft: Commit 3c371875 gegen review-ux-1, review-ui-1, review-code-1.

## Schwerpunkte
- Link zur Rollenverwaltung: `CORE_ROLES_PATH = '/verwaltung/rollen'` entspricht `ROLES_PATH` in web/app (`${ADMIN_PATH}/rollen`, auch auf main unverändert; die Route `/rollen` leitet dorthin weiter). Die Basis ist `coreOrigin(me.coreUrl)` aus /api/me: nur http(s), ohne Zugangsdaten, Query und Fragment, sonst gibt es keinen Link. Das ist kein offener Redirect, weil der Wert vom Server kommt und nicht aus der URL oder Eingabe. `target=_blank` hat `rel="noopener noreferrer"`. Der Hilfe-Anker `/hilfe/rollen#anlegen` existiert (docs/hilfe/de/rollen.md).
- Kontenseite bei fehlgeschlagenem GET /api/sub-cash: Nur noch years/accounts-Fehler ersetzen die Seite. Bei einem Fehler von sub-cash erscheint ein Alert mit „Noch einmal“. Die Liste zeigt „nicht geladen“, und „Rollen zuordnen“ ist ausgeblendet (`subCash && !subCashUnknown`). Ein PUT mit unbekanntem Bestand ist damit nicht mehr auslösbar. „Ändern“ und „Anfangsbestand“ bleiben benutzbar. Der Test deckt Karten und Tabelle ab, auch die Erholung nach „Noch einmal“.
- „Erneut prüfen“: `SubCashNone` ruft `me.refetch()` auf, `busy` kommt aus `isFetching`. Der Test prüft genau einen weiteren GET /api/me und den Wechsel zur Hauptsicht.
- `note` in check.tsx: `aria-describedby` über `useId` hängt nur bei gesetztem `note` dran. Der Hinweis liegt außerhalb des `<label>`, ist also nicht Teil des Namens. Der Test prüft Text, Beschreibung und das Verschwinden nach dem Abwählen.
- Tests: Die Schritte, der Link mit `_blank`, der Hilfe-Link, „kein ‚Kern‘“, der Hinweis „gibt es nicht mehr“, die Verzögerungs- und Prüf-Hinweise, der Fall ohne Rollen, der Rückweg „Kein Zugriff“ → Kassenbuch und der Fall nur sub-cash-Fehler sind Verhaltenstests ohne Implementierungsdetails. Die Locale-Strings kommen über `de.json`, daher kein Doppelpflegen.
- Offener Punkt „lesen + Teilkasse ohne buchen“: bleibt Folgejob. Die Änderung öffnet nichts Verbotenes. `NotForSubCash` sperrt weiter Übersicht und Einrichtung ohne Aufrufe an geschlossene Routen. Der neue Button „Zum Kassenbuch“ ist nur ein interner Link.

## Merge mit main (F4b, finanzen 2026.11.18)
`git merge-tree` meldet Konflikte (erwartbar, rein textlich bzw. Versionsstand):
- modules/finanzen/internal/api/server.go: Routen-Tabelle bzw. Imports. Beide Seiten behalten (sechs Audit-Routen plus Teilkassen-Routen). Danach prüfen, dass die Audit-Routen die Teilkassen-Sperre (`scope.go`) berücksichtigen. Die Prüfung kann nur der Maintainer nach dem Merge per Test belegen.
- modules/finanzen/module.json: Version (2026.11.19 setzen) und evtl. Rechte/Daten.
- modules/finanzen/README.md, docs/finanzen-verfahren.md, docs/datenschutz/finanzen.md: Textkonflikte; beide Abschnitte behalten.
- Außerdem berühren beide Seiten browserpruefung.md, docs/hilfe/de|en/finanzen-einrichten.md und -teilkasse.md sowie scope.go/vos.go; ohne Konfliktmarker gemeldet, aber nach dem Merge prüfen.
Nach dem Merge ./scripts/check und der Test aller Audit-Routen mit Teilkassen-Rolle erneut laufen lassen.

## Befunde
1. [niedrig] web/finanzen/src/components/sub-cash.tsx (Kommentar NotForSubCash) – der Kommentarblock ist ungleichmäßig umbrochen, die Zeile „this is intended, and leads back … nothing below loads, so no call reaches a route the server“ ist sehr lang → bei Gelegenheit neu umbrechen. Rein kosmetisch.
2. [niedrig] web/finanzen/src/components/sub-cash-dialog.tsx (Kommentar von SubCashDialog) – dasselbe, die Zeile „to a role that fits, with a link to the role management. Without the core the dialog“ ist zu lang → umbrechen.

Keine Befunde hoch oder mittel.

Urteil: OK
