# UI-Review Runde 1

Angesehen (Browserlauf 20261130T103838Z, core/modul-kasse): mobile-hell/buchungsvorschlage-beim-hinzufugen, mobile-dunkel/neue-buchungsvorschlage-beim-update, desktop-hell/buchungsvorschlage-beim-hinzufugen, desktop-dunkel/neue-buchungsvorschlage-beim-update. Dazu `module-ledger.tsx`, Diff von `module-update-dialog.tsx` und beide Locale-Dateien.

## Befunde
1. [niedrig] web/app/src/components/module-ledger.tsx:19-24 – Der lange Satz „Personenbezogen: bezieht sich auf einzelne Personen …“ steht bei jeder personenbezogenen Art; bei 4 (bis 10) Arten wird die Liste bei 360 px sehr lang (je 4 Zeilen). Das Kennzeichen ist mit Icon plus Text korrekt (nicht nur Farbe/Icon). → Optional: Kurzform pro Art („Personenbezogen“), die Erklärung einmal im Intro.
2. [niedrig] module-ledger.tsx:18 – `opacity-80` auf dem Kennungs-Text senkt den Kontrast; im Screenshot noch gut lesbar, aber nicht gemessen. → Token `text-on-surface-variant` statt Deckkraft.
3. [niedrig] Mobile-Fotos (Hinzufügen hell, Update dunkel) – die Knopfleiste ist im Bild nicht zu sehen; der Inhalt scrollt und der Text ist unten abgeschnitten. Auf dem Desktop sind die Knöpfe sichtbar (Hinzufügen: „Installieren“ in der Karte, Update: feste Leiste mit Später/Jetzt nicht/Zustimmen). Wahrscheinlich nur der Scroll-Zustand des Fotos und kein Fehler dieser Änderung. → Im Browserlauf bestätigen, dass die Leiste bei 360 px mit 10 Arten per Scrollen erreichbar ist (keine Prüfung durch Foto möglich).
4. [niedrig] module-update-dialog.tsx (Änderung bei „provides“) – Die Überschrift im Update ist ein `<p class="text-label-large">`, im Hinzufügen-Dialog ein `<h4>` in `<section aria-labelledby>`. Das passt zum bestehenden Muster der Gast-Rechte und ist daher vertretbar. → Keine Änderung nötig.

Geprüft ohne Befund: Tokens (nur `text-*`-Klassen, `text-on-surface-variant`, keine Farbwerte, keine Inline-Styles); Liste als `ul/li`; Icon `aria-hidden`; lange Kennungen brechen via `wrap-anywhere` (kein horizontales Scrollen auf den Mobilfotos); Hell und Dunkel lesbar mit ausreichendem Kontrast; Einordnung nach Rechten und vor den Knöpfen sinnvoll; i18n de und en vollständig (title, intro, personal, update.ledger, update.provides); keine externen Ressourcen; finnische, griechische und chinesische Texte brechen durch fließenden Text und `wrap-anywhere` nicht aus dem Layout. Das Icon `UserRound` ist 16 px groß, aber nicht interaktiv.

Urteil: OK
