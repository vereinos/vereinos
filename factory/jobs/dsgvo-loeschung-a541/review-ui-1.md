# UI-Review Runde 1

## Geltungsbereich
Die Änderung betrifft im Kern Backend-Logik (`core/internal/erasure`, `modcall`, `auth`, `members`, `store`, Schreibtisch-Quelle `core.erasure`). Der einzige Oberflächenanteil ist ein zusätzlicher Satz in der Rückfrage „Konto löschen“:

- `web/app/src/components/account-actions.tsx` – ein `<p className="text-body-medium">{t('accounts.delete.modules')}</p>` im bestehenden `ConfirmDialog` für `delete`.
- `web/app/src/locales/de.json`, `en.json` – neuer Schlüssel `accounts.delete.modules` (de + en).
- `web/app/src/pages/accounts.test.tsx` – vitest prüft den neuen Text im Dialog.

Die Schreibtisch-Quelle `erasureSource` (`core/cmd/vos-core/erasure_wiring.go`) liefert nur Titel/Text/URL/Count als Daten (`desk.Text{de,en}`) an die bestehende, unveränderte Schreibtisch-Darstellung – kein eigener Oberflächencode.

## Befunde
Keine. Die Änderung reiht sich unverändert in das bestehende Muster ein:

- **Material 3 / Tokens:** Die neue Zeile nutzt exakt die Klasse `text-body-medium`, die im selben Dialog bereits für die umgebenden Absätze verwendet wird. Keine festen Farben, keine Inline-Styles, keine neue Komponente – `ConfirmDialog` wird wiederverwendet.
- **Responsiv/360 px:** Es handelt sich um einfachen, umbrechenden Fließtext in einem `<p>` ohne feste Breite/`nowrap`; das Dialog-Layout ändert sich nicht. Keine neuen Bedienelemente, also keine neue 48-px-Anforderung.
- **Hell/Dunkel & Kontrast:** Da Farbe ausschließlich über die bestehende Textklasse kommt, gilt der bisherige, bereits geprüfte Kontrast unverändert für beide Themen.
- **Barrierefreiheit:** Reiner Textabsatz im Dialog, keine Information nur über Farbe, keine neuen interaktiven Elemente, Fokusreihenfolge unverändert.
- **PWA:** Keine externen Schriften/CDNs, Text kommt aus den lokalen i18n-Dateien.
- **Sprachen:** Der deutsche Satz ist mit Abstand der längste im Dialog („Die Daten des Kontos in den Modulen werden mitgelöscht, außer was gesetzlich aufbewahrt werden muss.“); da er als eigener, umbrechender Absatz steht wie die Nachbarsätze, ist kein Layoutbruch zu erwarten. Für andere Sprachen (Finnisch, Chinesisch, Griechisch, Bulgarisch) gibt es aktuell keine Quellen in diesem Projekt über de/en hinaus; das Verhalten bei langen Übersetzungen entspricht dem der bereits vorhandenen, ungeprüften Nachbartexte und ist kein neues Risiko.
- **Schreibtisch-Hinweis:** Titel/Text werden korrekt zweisprachig (`de`, `en`) geliefert, nennen nur Modul-IDs/Anzahl (keine Personen), Link zeigt auf `/verwaltung/module`. Rendering läuft über die bestehende, bereits abgenommene Schreibtisch-Darstellung.

Urteil: OK
