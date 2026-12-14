# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/imkerei/src/pages/sales/prices.tsx (`PriceRow`, `pending`) – Das Register-Muster (Ref + Effect, `dirty()` gegen gespeicherten Wert, `save()` über `mutateAsync` mit Fangen des Fehlers) ist korrekt: Das Ref wird je Render aktualisiert, es gibt keine veralteten Closures, und beim Abmelden wird der Eintrag gelöscht. Leere Preisfelder bei unbepreister Ware gelten nicht als geändert → "Weiter" speichert keine Scheinwerte. Kein Handlungsbedarf.
2. [niedrig] web/imkerei/src/pages/sales/setup-wizard.tsx (`next`) – Speichert parallel per `Promise.all`; bei teilweisem Fehlschlag bleiben die erfolgreichen Zeilen gespeichert, die fehlerhaften zeigen den Grund, der Assistent bleibt stehen. `saving` sperrt Doppelklick. Offline wird vor dem Speichern abgefangen. Korrekt.
3. [niedrig] web/imkerei/src/pages/sales/quick-sale.tsx (Bon) – `Reverse` nur bei vorhandenem `sale` (nicht bei wartendem Beleg), dort Text "reverseLater". Gleiche Rückfrage und Offline-Grund wie im Beleg. Korrekt.

Alle Punkte aus Runde 1 (UX 1–7, UI 1 und 3, Code 3) sind umgesetzt; Tests decken Weiter-speichert, Fehl-/Offline-Eingabe, Fertig-nur-mit-Preis, Bon-Storno (inkl. Lager zurück), Region-Attribute, Preis-Hinweis mit Link und Storno-Text der Auswertung ab und prüfen Verhalten.

Urteil: OK
