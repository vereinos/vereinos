# Code-Review Runde 3
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag nicht erforderlich); laut `build.md` Runde 3 grün (Log `.cache/check-r3.log`).

## Befunde

Keine Befunde mit Einstufung hoch/mittel/niedrig.

## Prüfung der Änderung

Die Änderung in `web/app/src/pages/admin-modules.tsx` (`SignInMissing`, Zeilen 834-915) verschiebt das Fehler-Div (`data-set-up-error`) aus dem `onSetUp`-Zweig heraus, sodass es unabhängig davon immer gerendert wird (leer bleibt es per `empty:hidden` unsichtbar). Ein neuer `errorRef` mit `tabIndex={-1}` plus ein `useEffect` mit Abhängigkeiten `[error, canSetUp]` holt den Fokus auf die Fehlermeldung, sobald `error` gesetzt ist **und** `onSetUp` fehlt (`canSetUp === false`).

- **Korrektheit:** Der Aufrufer (`admin-modules.tsx:466`) setzt `onSetUp` auf `undefined`, wenn der Katalogeintrag nach dem Neuladen fehlt oder `ingress !== true` ist – exakt der Fall, den der lokale `setUp()`-Handler in `SignInMissing` vor dem Wechsel des Zweigs noch mit `setError(...)` befüllt (der übergeordnete `setUp` in `admin-modules.tsx:265-279` liest den Katalog bei `catalog_differs` neu und wirft danach weiter, der lokale Catch-Block in `SignInMissing` setzt den Fehler, bevor der nächste Render mit fehlendem `onSetUp` den Knopf durch den Hilfelink ersetzt). Der lokale `error`-State bleibt beim Zweigwechsel erhalten, weil die Komponente eingehängt bleibt – der Fix adressiert den in Runde 2 offen gelassenen Fall korrekt.
- **Effekt-Hygiene:** Die Abhängigkeitsliste `[error, canSetUp]` verhindert wiederholtes Fokus-Stehlen bei unveränderten Werten (z. B. bei Re-Renders aus anderen Gründen); der Fokus wird nur beim tatsächlichen Übergang in den fehlerbehafteten, knopflosen Zustand gesetzt. Kein Nebenlauf-/Timing-Risiko, keine Ressourcen, die freigegeben werden müssten (kein Timer, kein Abonnement).
- **Test:** Der neue Test „keeps the error of 'Set up' and moves the focus to it when the entry left the catalog meanwhile“ (`admin-modules-manage.test.tsx:595-614`) deckt exakt dieses Szenario end-to-end ab: Katalog verliert den Eintrag nach `catalog_differs`, Knopf verschwindet (`[data-set-up]` ist `null`), Fehlertext erscheint weiterhin, und `document.activeElement` ist das Fehler-Div. Der Test prüft Verhalten (DOM-Zustand, Fokus), nicht Implementierungsdetails. Ohne die Code-Änderung schlägt er nachvollziehbar fehl (Fehler-Div existierte nur im `onSetUp`-Zweig). Die bestehenden Tests für den unveränderten Pfad (Knopf bleibt, Fokus bleibt auf Knopf) sind laut `build.md` weiterhin grün.
- **Einfachheit:** Minimal-invasiv; keine neue Abstraktion, keine neue Abhängigkeit; `canSetUp` als benannte Variable verbessert die Lesbarkeit des Effekt-Bedingungs-Ausdrucks.
- **Konventionen:** Kommentar erklärt das nicht offensichtliche Warum (Timing von Katalog-Neuladen vs. Fehleranzeige), Code auf Englisch, passt zum bestehenden Stil der Datei.

Urteil: OK
