# UI-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/components/account-roles.tsx:326,333,357` – Während eine Aktion läuft (`busy`), setzt der Entziehen-Knopf im Chip sowie „Rolle vergeben“ `aria-disabled` ohne sichtbare Änderung (die Dimm-Klasse `opacity-38` hängt nur an `reason`, nicht an `busy`). Für Screenreader-Nutzende wirkt der Knopf kurzzeitig deaktiviert, für sehende Nutzende nicht erkennbar. Unkritisch, da der Zustand durch `inFlight`-Sperre sehr kurz ist und keine Fehlbedienung zulässt → beim nächsten größeren Umbau dieselbe Dimm-Klasse auch bei `busy` anwenden oder einen Ladezustand anzeigen.

Urteil: OK
