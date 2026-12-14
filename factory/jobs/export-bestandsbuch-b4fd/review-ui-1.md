# UI-Review Runde 1

## Befunde
1. [niedrig] web/e2e/flows/core/export.spec.ts – Vorhandener Browsercheck-Hinweis „Ziel < 48 px“ beim Radio-Input (`input.size-5.shrink-0`, 20×20 px) im Schritt „Datenart“ ist nicht neu durch diese Änderung verursacht, trifft aber jetzt auch die neue Option „Bestandsbuch (Tierarzneimittel)“. Da das anklickbare Label ≥ 48 px hoch ist, ist das unkritisch, aber für Touch mit kleinem Finger evtl. knapp → bei Gelegenheit das sichtbare Radio-Icon vergrößern oder `appearance` per Token anpassen (kein Blocker für diese Runde).

Geprüft: `app-shell.tsx` (reine Verschachtelung des neuen `ExportAccessProvider`, keine Klassen-/Token-Änderung), `export-access.tsx` (keine Oberfläche, nur Logik/Guard; Ladezustand nutzt bestehende `role="status"`-Pattern und i18n `admin.loading`, Rest fällt an `Forbidden`-Komponente durch), `destinations.ts`/`navigation.tsx`/`settings-menu.tsx`/`admin-home.tsx` (neues Feld `exportAccess` steuert nur Sichtbarkeit der bestehenden Kachel/Menüpunkte, keine neuen Stile), `locales/de.json` und `en.json` (Text für `admin.home.export` sprachlich konsistent angepasst, kein Platzproblem erkennbar). Material-3-Tokens, Farben und Abstände unverändert gegenüber dem bestehenden Export-Assistenten.

Browsercheck-Bericht (`WT/.cache/browsercheck/20261110T153305Z`, `--core --flow core/export`): 4/4 grün (Desktop/Mobil × Hell/Dunkel), CSP ok, keine Fehlerfunde. Stichprobe der Screenshots „Datenart“ und „Spalten und Filter wählen“ (mobil hell/dunkel) zeigt die neue Option „Bestandsbuch (Tierarzneimittel)“ mit Modul-Untertitel korrekt eingefügt, Kontrast in beiden Themen gut, „personenbezogen“-Hinweis bei Lieferant/Angewendet von als Text (nicht nur Farbe) sichtbar, kein horizontales Scrollen bei 360 px. Die beiden gemeldeten Hints (Skip-Link 48×24 px, Radio-Input 20×20 px) sind laut Build-Notiz bereits aus früheren Runden bekannte, nicht blockierende Ziele und durch diese Änderung nicht neu entstanden.

Urteil: OK
