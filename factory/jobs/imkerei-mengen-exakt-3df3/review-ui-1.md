# UI-Review Runde 1

## Befunde

Der Diff ändert keine Markup-/Style-Dateien und fügt keine neuen Komponenten hinzu. Betroffen sind nur:
- `web/imkerei/src/components/treatment-fields.tsx` – reine Logik, welcher Wert (gespeicherte vs. gerundete Menge/Einheit) in bestehende Formularfelder geschrieben bzw. aus ihnen gelesen wird. Das Eingabefeld, sein Label, Typ und Markup bleiben unverändert.
- `web/imkerei/src/lib/actions.ts`, `web/imkerei/src/test/fake-server.ts` – kein UI-Code (Datenaufbereitung/Testdoppel).
- `web/e2e/flows/imkerei/behandlungen.spec.ts`, `web/imkerei/src/treatments.test.tsx`, `web/imkerei/src/edit-offline.test.tsx` – Tests, keine Oberfläche.
- `modules/imkerei/README.md` – Dokumentation.

Da keine Design-Tokens, Layout, Responsiv-, Theme- oder Barrierefreiheits-relevanten Stellen berührt werden, gilt der Bereich als nicht betroffen.

1. [niedrig] `web/imkerei/src/components/treatment-fields.tsx:48` (`dose: typeof quantity === 'number' ? String(quantity) : ''`) – Die Vorbelegung zeigt weiterhin einen Punkt (`2.5`) statt des lokal erwarteten Kommas (`2,5`), weil `String(quantity)` wie bisher ungeändert übernommen wurde. Das ist kein neues Problem dieser Änderung (vorher wurde ebenso die – damals gerundete – Menge mit `String()` eingesetzt), sondern eine vorbestehende Eigenheit, die der Bauauftrag selbst als möglichen Folgeschritt benennt. Nutzerinnen können trotzdem mit Komma weiter eingeben (laut `build.md` ungeändert geprüft). → Als eigenen kleinen Folgeauftrag einplanen: Vorbelegung über die vorhandene Locale-/Zahlenformatierung aus `web/ui` statt `String()` ausgeben.

## Einschätzung
Keine neuen Oberflächenbausteine, keine festen Farben/Inline-Styles, keine Änderung an Responsive-, Theme- oder Barrierefreiheits-relevantem Markup. Der einzige UI-nahe Befund ist niedrig und vorbestehend, kein Rückschritt durch diese Änderung.

Urteil: OK
