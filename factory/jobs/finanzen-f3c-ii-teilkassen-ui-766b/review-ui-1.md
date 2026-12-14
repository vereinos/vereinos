# UI-Review Runde 1
Geprüft: Diff web/, Screenshots teilkasse (360 px hell/dunkel: Konten, Kassenbuch der Teilkasse), Quelltext der Komponenten. Zuordnungsdialog, NoAccess-Seiten, „Kern nicht erreichbar“ und „keine Kasse zugeordnet“ liegen nicht als Screenshot vor; dort nur Quelltext geprüft.

## Befunde
1. [niedrig] web/finanzen/src/components/sub-cash-dialog.tsx:78 – Das deaktivierte Kästchen (Grenze 8) ist nur grau; die Erklärung steht als allgemeiner Satz „Höchstens 8 Rollen…“ in der Gruppe (aria-describedby am fieldset) und ist immer sichtbar. Information also nicht nur über Farbe, passt. Der Satz wirkt aber auch bei weniger als 8 gewählten Rollen gleich → optional bei full einen Zusatz „Grenze erreicht“ zeigen.
2. [niedrig] web/finanzen/src/components/sub-cash-dialog.tsx:62 – Vollbild am Handy (max-medium:h-dvh, rounded-none) und Sichtbarkeit der Knöpfe „Speichern/Abbrechen“ bei langer Rollenliste ist per Screenshot nicht belegt → im Browsercheck-Ablauf einen Schritt „Dialog offen“ (360 px, hell/dunkel) ergänzen; prüfen, dass Liste scrollt und Knöpfe erreichbar bleiben.
3. [niedrig] web/finanzen/src/components/sub-cash.tsx:41 – Fehlerzustand und Leerzustand nutzen vorhandene Komponenten (Alert, Button, Empty), Tokens, role="alert", keine festen Farben; Wiederholen-Knopf folgt der Standardgröße. Kein Mangel, nur ohne Screenshot bestätigt.

Bestätigt gut:
- Tokens: nur Klassen aus web/ui (text-body-*, text-on-surface-variant, accent-primary), keine festen Farben, keine Inline-Styles; Check, FormDialog, Modal, Empty, NoAccessPage, HelpLink wiederverwendet.
- Zielgrößen: „Rollen zuordnen“ ca. 48 px hoch (Screenshot), Kästchenzeile min-h-12.
- Barrierefreiheit: Zugänglicher Name „Rollen zuordnen für {code}“ beginnt mit dem sichtbaren Text „Rollen zuordnen“ (WCAG 2.5.3); fieldset mit legend „Rollen“; Label je Kästchen; Dialog benannt über Titel.
- Responsiv/Hell-Dunkel: Karten bei 360 px ohne Seitenrolle, Knöpfe umbrechen sauber; Kassenbuch der Teilkasse (Menü mit zwei Einträgen, Hinweis statt Endbestand) in Dunkel lesbar, Kontrast unauffällig. Tabelle ab 840 px mit neuer Spalte „Teilkasse“ (break-words) bricht lange Rollennamen um.
- Sprachen: Texte umbrechen (break-words), keine festen Breiten; Finnisch/Chinesisch nicht eigens belegt, aber kein starres Layout.
- PWA/Offline: Zustände „Kern nicht erreichbar“ mit „Erneut versuchen“ und Dialog ohne Kern mit Fehlermeldung statt Liste vorgesehen; keine externen Ressourcen.

Urteil: OK
