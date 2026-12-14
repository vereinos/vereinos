# UX-Review Runde 1
## Befunde
Kein Assistent nötig (Spec sieht keinen vor) – passt.

Geprüft: Umschalter Liste/Karte (Icons, `aria-pressed`, `role=group`, Label „Ansicht der Stände“), Kachel-Hinweis mit Host nur bei Liste, Hinweis „n Stände ohne Ort …“ mit korrektem Plural (de: `unplaced_one`/`unplaced_other`), Marker mit `title` und `aria-label` („Stand „Name“ öffnen“), Klick/Enter/Leertaste navigieren zum Stand, Fehlertext der Karte verweist sinnvoll auf die weiter nutzbare Liste, alle neuen Texte über i18n (de/en vollständig, keine Fachbegriffe). Screenshots (Desktop/Mobil, hell) zeigen eine aufgeräumte Karte mit klar erkennbaren Markern, Zoom-Knöpfen und Attribution; der Umschalter ist auch auf dem Handy gut antippbar (segmentierte Knöpfe, min-h-12).

Zustände bedacht: kein Umschalter offline, ohne Kartenkonfiguration (`me.map` null) oder ohne platzierte Stände (laut Code in `apiary-list.tsx`); leere Stand-Liste separat behandelt; Fehler beim Kartenladen zeigt eigenen Text statt Absturz. Die Liste bleibt als barrierefreie Alternative immer erreichbar, Standardansicht ist immer „Liste“ – gut für ehrenamtliche Nutzer, die selten im System sind und nicht versehentlich Standort-Daten an den Kachel-Host schicken sollen.

Keine hohen oder mittleren Befunde gefunden.

1. [niedrig] `apiary-list.tsx` `ViewSwitch` – Der Kachel-Hinweistext erscheint nur unterhalb des Umschalters, nicht sichtbar verknüpft mit dem „Karte“-Knopf außer über `aria-describedby`; für sehbehinderte Maus-Nutzer ohne Screenreader ist der Zusammenhang „warum lädt jetzt etwas von einer fremden Adresse“ nur über die Nähe erkennbar. Unkritisch, da Text klar und Platzierung eindeutig neben dem Umschalter steht – keine Änderung nötig, nur als Beobachtung für künftige Jobs (z. B. 2h-iii) festgehalten.

Urteil: OK
