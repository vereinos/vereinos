# UI-Review Runde 3

## Befunde

Keine.

## Geprüft, unauffällig – mittlerer Befund aus Runde 2

- **Fehlerbereich immer gerendert:** `data-set-up-error` steht jetzt außerhalb des `onSetUp`-Zweigs, am Ende von `SignInMissing` (`web/app/src/pages/admin-modules.tsx:893-902`), und wird unabhängig davon gerendert, ob der Knopf da ist. Leer bleibt er über `empty:hidden` unsichtbar – wie zuvor schon beim Dialog-Pendant genutzt, kein neues Muster.
- **`tabIndex={-1}` + Fokus nur ohne Knopf:** `errorRef`/`tabIndex={-1}` sind gesetzt; der `useEffect` fokussiert nur, wenn `error` gesetzt **und** `canSetUp` (`onSetUp !== undefined`) falsch ist (`admin-modules.tsx:848-855`). Solange der Knopf bleibt, bleibt der Fokus unverändert auf ihm – der bestehende Test „reads the catalog again …“ prüft das weiterhin und ist unverändert grün geblieben.
- **Live-Region weiter korrekt:** `aria-live="assertive"`/`aria-atomic="true"` sind am (jetzt einzigen) Fehler-Div unverändert vorhanden. Da das Div nicht mehr zwischen den Zweigen ein- und ausgehängt wird, sondern durchgehend im Baum steht, gibt es keine zusätzliche Mount/Unmount-Ansage mehr als vorher – im Gegenteil, das bisherige Verschwinden des Elements beim Zweigwechsel ist weg, was das Risiko einer stillen (nicht angesagten) Fehlermeldung beseitigt, ohne eine neue Doppelansage einzuführen.
- **`aria-describedby`:** bleibt unverändert auf den Knopf bezogen (`aria-describedby={error ? \`${titleId} ${errorId}\` : titleId}`), weiterhin nur im Knopf-Zweig gesetzt; das ist unproblematisch, da ohne Knopf nichts mehr beschrieben werden muss und der Fokus stattdessen direkt auf dem Fehlertext liegt.
- **Kein leerer fokussierbarer Bereich:** Der Effekt ruft `.focus()` nur bei vorhandenem `error`-Text auf; ist `error` leer, bleibt das Div per `empty:hidden` aus dem Rendering-Fluss entfernt und wird nicht fokussiert. `tabIndex={-1}` nimmt das Element ohnehin aus der sequentiellen Tab-Reihenfolge, ein für sich leer fokussierbarer Bereich entsteht nicht.
- **Neuer Test** „keeps the error of "Set up" and moves the focus to it when the entry left the catalog meanwhile“ (`admin-modules-manage.test.tsx:595-614`) bildet genau das Szenario aus Runde 2 nach (Katalogeintrag verschwindet nach `catalog_differs`), prüft Fehlertext und `document.activeElement === error` – ohne die Änderung schlägt er fehl, da das Fehler-Div sonst entfernt wäre.
- **Material 3 / Tokens, Responsiv, i18n:** keine neuen festen Farben, keine Inline-Styles, keine neuen Texte oder Layoutänderungen in diesem Diff; wiederverwendete Klassen (`text-body-medium`, `text-error`, `empty:hidden`) wie beim Dialog-Pendant.
- **Regression:** Dialog-Pendant (`module-dialogs.tsx`) unverändert in diesem Diff, kein Rückschritt dort; Build-Hinweise bestätigen, dass der Knopf-Zweig bei vorhandenem `onSetUp` unverändert bleibt.

Urteil: OK
