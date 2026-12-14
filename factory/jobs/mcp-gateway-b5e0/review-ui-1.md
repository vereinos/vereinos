# UI-Review Runde 1

## Befunde
1. [niedrig] web/app/src/components/mcp-connections.tsx:97 – Der Hilfe-Link im leeren Zustand öffnet die eingebaute Hilfeseite `/hilfe/ki-anwendungen` statt wörtlich `docs/mcp.md` (Spec-Formulierung). Build-Notiz begründet das sinnvoll (Oberfläche kann `docs/` nicht ausliefern, `docs/mcp.md` verweist zurück) → keine Änderung nötig, nur zur Kenntnis.
2. [niedrig] Browsercheck-Hinweise (kein Fehler, Exit 0): „Ziel < 48 px“ für den wiederverwendeten `HelpLink` (252 × 17 px) auf `/konto/sicherheit` mobil – betrifft die bestehende, überall genutzte `HelpLink`-Komponente, nicht neu durch diese Änderung eingeführt (gleiches Muster in admin-ai.tsx, admin-modules.tsx, domain-setup.tsx usw.). „color-contrast (ungeprüft)“ für `text-body-medium` im `Dialog` „Trennen bestätigen“ ist ebenfalls eine axe-Unschärfe am wiederverwendeten `Dialog`, kein neuer Fehler.

## Prüfung
- **Material 3:** `connect.tsx` nutzt `AuthLayout`, `Dialog`, `Button`, `HelpLink` unverändert wieder; `mcp-connections.tsx` fügt sich über `cardClass` in `security.tsx` ein. Keine Inline-Styles, keine festen Hex-Farben (geprüft per grep), ausschließlich Tailwind-Token-Klassen (`text-title-large`, `bg-tertiary-container`, `text-on-tertiary-container`, `rounded-large` …).
- **Responsiv:** `break-all`/`break-words` an allen Stellen mit potenziell langen Werten (Client-Host, Redirect-URI, Verbindungsname); Liste der Verbindungen bricht ab `medium:` auf eine Zeile um, davor gestapelt. Browsercheck lief für mobile (360 px) und desktop, beide Themen – 48/48 grün, keine horizontale Seitenrolle gemeldet.
- **Hell/Dunkel:** Browsercheck deckt `desktop-dunkel/-hell` und `mobile-dunkel/-hell` für `core/ki-anwendungen` ab, Status überall „grün“.
- **Barrierefreiheit:** `aria-live` für Status-/Fehlermeldungen, `aria-labelledby` an den Abschnitten, `role="alert"`/`role="status"`, `aria-label` am „Trennen“-Button mit Namen, `Globe`/`ShieldAlert`/`Bot`/`Unlink`-Icons durchgehend `aria-hidden`. Drittland-Hinweis ist Text, nicht nur Farbe/Icon.
- **PWA/CDN:** keine externen Schriften oder CDN-Verweise in den neuen Dateien; Icons aus `lucide-react` (bereits Projektabhängigkeit).
- **Sprachen:** de/en-Texte vorhanden, teils mit Platzhaltern für Host/Name (lange Werte); durch `break-all`/`break-words` abgefangen. Keine Hinweise auf Umbruchprobleme im Browsercheck-Bericht.

Urteil: OK
