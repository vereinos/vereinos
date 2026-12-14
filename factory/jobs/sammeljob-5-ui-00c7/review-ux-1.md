# UX-Review Runde 1

## Befunde

Keine Befunde bei hoch oder mittel.

1. [niedrig] `web/app/src/pages/admin-terminal.tsx` – Die Zielmarke nach dem Terminal (`[data-terminal-after]`) hat keinen zugänglichen Namen und `focus:outline-hidden`; ein Tastaturnutzer ohne laufende Sitzung landet nach dem Sprunglink auf einem unsichtbaren, unbenannten Punkt ohne Fokusring und ohne Ansage, was leicht wie „Fokus verloren“ wirkt → optional: `aria-label` (z. B. „Ende des Terminals“) oder direkt auf das nächste sichtbare Element (den Reconnect-/Hinweisbereich) fokussieren, falls eines sinnvoll existiert.
2. [niedrig] Text „Terminal überspringen“ / „Skip terminal“ ist kurz, klar und ohne Fachjargon, passt zum vorhandenen Sprunglink „Zum Inhalt springen“; keine Änderung nötig.

## Prüfpunkte im Einzelnen

- **Sprunglink „Terminal überspringen“**: Text kommt über i18n (`admin.terminal.skip`, de „Terminal überspringen“, en „Skip terminal“), klar und konsistent mit dem bestehenden Begriff „Terminal“ aus Kachel/Überschrift. Er ist nur bei Fokus sichtbar (`sr-only` + `focus:not-sr-only`, gemeinsame Klasse mit dem Sprunglink der Hülle) und misst dann mindestens 48 px. Sprungziel: bei laufender Sitzung der Fokus auf „Beenden“ (sinnvoll – der naheliegendste nächste Schritt), sonst auf eine unsichtbare Zielmarke direkt nach dem Terminal (`tabIndex=-1`), damit Tastaturnutzer nicht durch die komplette xterm-Fläche tabben müssen. Der Sprung läuft über `onClick`/`preventDefault`, nicht über einen URL-Hash, wie in der Spec gefordert; der Router reagiert also nicht, es gibt keinen unerwünschten Sprung „ohne Sitzung“. Siehe Befund 1 zur fehlenden Benennung der Zielmarke.
- **Fehlerort in Modul-Dialogen**: Beide Dialoge zeigen die Fehlermeldung jetzt konsistent unter der Knopfzeile, wie in der Modulübersicht. Bei „Entfernen“ bleibt der Fokus auf dem Knopf, der Fehler wird per `aria-live="assertive"` vorgelesen und über `aria-describedby` mit dem Knopf verknüpft – gute Lösung für Screenreader-Nutzer, die sonst den Kontext verlieren würden, wenn der Fokus sprunghaft wechselt. Bei „Hinzufügen“ bleibt die bestehende Logik (Fokus auf den Fehler nur, wenn der Eintrag aus der Liste verschwunden ist) erhalten, nur die Position hat sich geändert. Für ehrenamtliche Nutzer, die selten im System sind, ist die einheitliche Fehlerstelle an derselben Stelle wie auf der Modulübersicht hilfreich, weil sie nicht neu lernen müssen, wo der Fehler steht.
- **Doku `docs/browserpruefung.md`**: Beschreibt die neue Einstufung „Ziele unter 48 px“ als Befund statt Hinweis, nennt alle Ausnahmen (Fließtext, Label, Stretched Link, Sprunglink/unsichtbare Eingabe) verständlich und ergänzt den Ablauf `core/terminal` um den neuen Schritt „Sprunglink“ sowie den Selbsttest um `target`. Die Doku ist in sich konsistent mit den Code-Änderungen und bleibt auf Deutsch wie vorgeschrieben.
- **Assistent**: Kein neuer Assistent in diesem Job; betrifft also „Später“/„Jetzt nicht“ nicht.
- **CLI**: `./scripts/browsercheck --selftest`-Hilfetext/Ausgabe wird laut Build-Protokoll um `target` ergänzt, Begriff deckt sich mit der Oberflächen-Doku.
- **Zustände**: Fehler-, Lade- und Leerzustände der Dialoge unverändert in der Logik, nur die Position der Fehlermeldung hat sich verschoben; keine neuen Lücken erkennbar.

Urteil: OK
