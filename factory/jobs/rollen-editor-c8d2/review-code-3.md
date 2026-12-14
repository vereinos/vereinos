# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (`# skipped 0`, alle Go-Pakete `ok`, inkl. `core/internal/manifest`, `core/internal/oidc`, `core/internal/ingress`, `core/internal/supervisor`, `core/internal/roles`)

## Nachprüfung Runde 2
Runde 2 schloss mit `Urteil: OK` (Code und Security), ohne offene Punkte. Diese Runde setzt nur den Auftrag aus `review-security-2.md` (Stabilitätshinweis des Orchestrators) um: vorher installierte Manifeste mit jetzt verbotenen Namen sollen den Kern nicht ausfallen lassen.

## Prüfung der Nacharbeit (Commit 07fc343)

- **Trennung streng/weich konsistent umgesetzt:** `Parse` (Installation/Update: `oidc.SetClient`/`SetManifestTx`, `modules/jobs.go`, `modules/updates.go`, `supervisor/catalog.go:199`, `supervisor/signedcatalog.go`) bleibt unverändert streng. `ParseInstalled` (Start/Reload: `oidc.ClientManifests`, `scanClient`, `ingress.Load`/`setTx`, alle gelesenen `supervisor/*.go`-Stellen für gespeicherte `module.json`) lässt nur Namen weg, die gegen die neuen Label-Regeln verstoßen; harte Fehler (fehlendes/leeres `en`, Version, fremdes Recht, unbekanntes Feld) bleiben Fehler – das deckt `TestParseInstalled` tabellengetrieben ab (beide Pfade je Fall gegenprüft: `Parse` lehnt genau dann ab, wenn Namen entfernt wurden).
- **`checkRightName` sauber herausgezogen:** `validateRightNames` (hart) und `dropInvalidLabels` (weich) teilen sich dieselbe Regel, keine Duplikation, kein Drift zwischen beiden Pfaden.
- **Keine PII/Inhalte im Log:** `ClientManifests` warnt nur mit `client=<id> fields=[…]`, nie mit dem verworfenen Namen selbst. `TestStoredManifestWithRefusedNames` prüft das explizit (sucht nach `"Kern"`, `"aaaa"`, `"ää"` im Log und erwartet deren Abwesenheit) – das ist eine echte Verhaltensprüfung, kein Implementierungsdetail.
- **`roles.Catalog`:** Der Fallback-Name `{"en": <ID>}` führt dazu, dass die Gruppe keinen Namen trägt, damit die Oberfläche die Kennung nicht doppelt zeigt. Getestet in `TestCatalogGroupFallbackName` und im End-to-End-Test im vos-core-Paket.
- **Dokumentation** (`docs/rollen.md`, `sdk/pflicht-endpunkte.md`) beschreibt das neue Verhalten korrekt und deckungsgleich mit dem Code (weicher Pfad nur bei Start/Reload, Update/Installation bleiben streng, kein Inhalt im Log).
- **Stabilität/Modulgrenze:** Die Änderung betrifft ausschließlich Kern-Pakete, keine Modul-API. Ein Modul mit unzulässigem Namen fällt nicht mehr komplett aus (kein Katalogeintrag, keine Anmeldung, keine Oberfläche), sondern bleibt mit Fallback-Anzeige funktionsfähig – das war genau der Auftrag.
- **Stil:** `decode`/`Parse`/`ParseInstalled` sind klar benannte, kleine Funktionen; Kommentare erklären das Warum (z. B. warum `en` schon vor `validLabel` scheitert). Keine neue Abhängigkeit.

## Kleinerer Hinweis (kein Blocker)

1. [niedrig] `core/internal/roles/catalog.go:76` – Die Heuristik `maps.Equal(m.Name, map[string]string{"en": m.ID})` unterscheidet nicht zwischen „Name wurde von `ParseInstalled` verworfen“ und „ein Modul hat zufällig genau diesen Namen gewählt“ (z. B. ein Modul `wiki`, dessen englischer Name tatsächlich `wiki` ist und das sonst keinen deutschen Namen angibt). In diesem seltenen Fall verschwindet der – gültige – Name aus der Gruppenüberschrift, obwohl nichts verworfen wurde. Rein kosmetisch (die Kennung wird ohnehin angezeigt), kein Sicherheits- oder Korrektheitsproblem im Sinne der Spec. Keine Änderung nötig, nur zur Kenntnis für künftige Module.

## Abdeckung der Akzeptanzkriterien
Diese Runde erweitert keine der ursprünglich in `spec.md` genannten AK 1–12 (die waren laut Runde-1/2-Reviews bereits erfüllt), sondern setzt einen zusätzlichen, vom Orchestrator beauftragten Stabilitätspunkt um. Dafür gibt es eigene, verhaltensbezogene Tests auf allen betroffenen Ebenen (`manifest`, `roles`, `supervisor`, `vos-core`-Integrationstest mit echtem `oidc_clients`-Eintrag).

Urteil: OK
