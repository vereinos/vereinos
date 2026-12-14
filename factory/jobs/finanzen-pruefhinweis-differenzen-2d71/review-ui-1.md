# UI-Review Runde 1

Angesehen: `mobile-hell`, `mobile-dunkel`, `desktop-hell` (jeweils `zur-durchsicht-y-1/02-…aufgeklappt.png`) und `mobile-hell/01-…zugeklappt.png`. Dazu der Diff von `audit.tsx`, `types.ts` und der Tests (ohne Locales).

## Befunde
Keine Befunde der Stufen hoch oder mittel.

- Tokens: im Diff keine festen Farben und keine Inline-Styles. Verwendet werden `text-primary`, `text-on-surface-variant`, `bg-surface-container-low` und `border-outline-variant`. Der Abschnitt läuft über `FactSection` ohne `warn`. Er hat also keine Fehlerfarbe und kein Warnsymbol, und der Test prüft, dass `error|destructive` nicht im Markup steht.
- Einfügung: gleiches `<details>`-Muster, gleiche Überschriftenebene `h3` und gleiche Zählung wie die Nachbarn. Zugeklappt steht er nach „Kassendifferenzen (0)“. Die Foto-Zeile ist so hoch wie die Nachbarn (rund 56 px bei 360 px Breite, also ≥ 48 px).
- 360 px: keine Seitenrolle erkennbar. Erklärtext und „Keine“ brechen sauber um.
- Hell und dunkel: Text, Chevron und Hilfelink sind in beiden Themen gut lesbar. Das Dunkel-Foto zeigt keine Auffälligkeit.
- Hilfe: „Nach welchen Regeln steht etwas hier?“ steht als Text mit Symbol (nie das Symbol allein). Die Zeile ist im Foto etwa 40 px hoch, das Ziel ist also nicht deutlich zu klein. Die Spec des Jobs (AK 6) und der e2e-Test prüfen ≥ 48 px.
- Trefferliste (nur per Code beurteilt, kein Bild): sie nutzt dieselben Bausteine wie die bereits fotografierten Nachbarn Stornos und Kassendifferenzen, nämlich `Items`, `dl`, `Row` und `Block`.
  - Beträge: rechtsbündig mit `tabular-nums` und `whitespace-nowrap`.
  - Lange Kontonamen: `break-words` in `Row`, sie brechen also sauber.
  - Der Grund steht in `Block` mit `break-words`.
  - Belegnummer: `DocNo` ist ein Link mit `min-h-12` (48 px) und Fokusring. Ohne Leserecht ist es Text mit `break-all`.
  - Die Liste ist damit kein neues Layout. Ein eigener Bildbeleg ist nicht nötig, vitest deckt die Trefferfälle in de und en ab.
- Sprachen: keine festen Breiten. Lange deutsche und finnische Texte sowie CJK, Griechisch und Bulgarisch brechen über `break-words` und `min-w-0` um.
- PWA: keine externen Ressourcen. Der Abschnitt ist reine Anzeige, ein Offline-Fall kommt nicht dazu.

Urteil: OK
