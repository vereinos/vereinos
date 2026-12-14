# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/role-edit.tsx` (Schritt 2, Rückfrage beim Abwählen) – „Alle abwählen“ als Bestätigungstext ist eindeutig, aber es gibt keinen Abbrechen-Button neben „Alle abwählen“ im Dialog selbst sichtbar benannt; das Schließen (ESC/Rahmen) übernimmt die Abbrechen-Rolle implizit über `onClose`. Für ältere, seltene Nutzer wäre ein beschrifteter „Abbrechen“-Knopf neben „Alle abwählen“ klarer als sich auf ESC/Overlay-Klick zu verlassen. → Prüfen, ob `ConfirmDialog` einen sichtbaren Abbrechen-Knopf zeigt (im Diff nicht ersichtlich, nur `confirmLabel`); falls nicht vorhanden, ergänzen.
2. [niedrig] Zusammenfassung (Schritt 3) – automatisch ergänzte Rechte werden mit Badge „automatisch ergänzt“ markiert, das ist gut; es fehlt aber ein kurzer Hinweis, warum (z. B. „weil benötigt für X“), was bei vielen ergänzten Rechten unklar bleiben könnte. In der Praxis dürfte die Liste kurz genug sein (max. 8 Voraussetzungen je Recht), daher nicht spec-relevant und unterhalb der Hoch/Mittel-Schwelle.
3. [niedrig] `docs/hilfe/de|en/rollen.md` – die Anker `#voraussetzungen` und `#ausweitung` existieren und werden korrekt von den beiden Hilfe-Links im Editor referenziert; sauber umgesetzt, kein Befund.

## Positiv (keine Korrektur nötig, aber geprüft)
- Ablauf passt zur Spec: drei Schritte (Name → Rechte → Zusammenfassung), Bereiche standardmäßig eingeklappt mit „N von M ausgewählt“ im Kopf, per Tastatur auf-/zuklappbar (`aria-expanded`, `button`/`fieldset`), Zähler wird live angesagt (`aria-live`).
- Abhängigkeiten: Ankreuzen wählt Voraussetzungen automatisch mit und zeigt „Benötigt: …“; Abwählen einer gebrauchten Voraussetzung öffnet eine klare Rückfrage mit den betroffenen Rechten statt einer technischen Fehlermeldung.
- Lücken bei bestehenden Rollen werden beim Öffnen automatisch ergänzt und mit einem verständlichen Hinweis „Fehlende Rechte ergänzt“ erklärt, nicht stillschweigend.
- Fehlertexte: `missing_requirement` wird in CLI (`stand_apply.go`) und Oberfläche (`admin-transport.tsx`, `role-editor.tsx`/`roleProblem`) in verständliche, i18n-geführte Sätze übersetzt, nie der Rohcode angezeigt. CLI- und UI-Formulierung sprechen vom gleichen Konzept wie in der Oberfläche beschrieben.
- Kein Einführungsassistent, daher zu Recht kein „Später“/„Jetzt nicht“, sondern „Zurück“/„Weiter“/„Abbrechen“ mit Rückfrage bei ungespeicherten Änderungen (`DiscardDialog`), wie in der Spec vorgesehen.
- Zustände: Laden, Fehler mit „Erneut versuchen“, Rolle gelöscht/weg, ohne Rechte (`Forbidden`), eingebaute Rolle (nicht editierbar) und entfernte Module (eigener „Removed“-Abschnitt) sind alle bedacht.
- Texte: klar, ohne Fachjargon, durchgehend über i18n (de + en, beide Dateien im Diff synchron ergänzt). Barrierefreiheit beachtet (Zielgröße min. 48 px, `aria-describedby` für Erklärung/Voraussetzung/Begründung bei Nichtwählbarkeit).
- Kollision der Kennung „neu“ mit der Route wurde bedacht und über `?bearbeiten` sauber gelöst, ohne bestehende Rollen zu beeinträchtigen.

Keine hohen oder mittleren Befunde gefunden; die Umsetzung entspricht der Spec und ist für die Zielgruppe (ehrenamtliche Vorstände, seltene Nutzung, Handy) gut nachvollziehbar.

Urteil: OK
