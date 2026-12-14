# UI-Review Runde 1
Gesehen: mobile-hell 01–11; mobile-dunkel 01, 04, 05, 07, 09; desktop-hell 01, 05, 07 (alle unter `.cache/browsercheck/20261202T083149Z/screenshots/finanzen/eingangskorb-trennen/<projekt>/quelle-trennen-und-wieder-anschliessen/`). Dazu der Diff der Oberfläche (ohne locales).

## Befunde
Keine Befunde mit Stufe hoch oder mittel.

Geprüft und in Ordnung:
- Tokens: keine festen Farben, nur Klassen aus `web/ui` (`bg-surface-container-low`, `text-error`, `text-on-surface-variant`); keine Inline-Styles. Wiederverwendet: `Button`, `ConfirmDialog`, `HelpLink`, `Message`.
- 360 px: keine Seitenrolle. Knöpfe „Quelle trennen“, „Wieder anschließen“, „Trennen“, „Zurück“, „Weiter“ sind etwa 48 px hoch (Foto 01, 04, 07, 11).
- Rückfrage: Auf 360 px zeigen Foto 04 und 05 beide den vollständigen Dialog. Hinweis (Zahl der Vorschläge), „Hilfe zum Trennen“, „Abbrechen“ und „Trennen“ stehen zusammen im Bild, ohne Scrollen. Die Aufteilung auf zwei Fotos ist ausreichend, 05 ist nur ein Duplikat von 04. Das gilt auch für mobile-dunkel. Foto 06 („Zahl hat sich geändert“) zeigt den roten Hinweis über dem Text und die Knöpfe im Bild.
- Hell/Dunkel: Karte, Dialog, getrennte Karte und Abstimmung sind in beiden Themen lesbar (mobile-dunkel 01, 04, 05, 07, 09). Der Knopf „Trennen“ ist kontrastreich gefüllt.
- „Hilfe“: immer Symbol mit Text („Hilfe zum Trennen“, „Hilfe: Warum Trennen nicht geht“, „Hilfe zum Wieder anschließen“), nie das Symbol allein.
- Keine Information nur über Farbe: Der Hinweis „Zahl geändert“ ist rot und hat zusätzlich einen Text und `role="alert"`. Die Abstimmung zeigt Warnsymbol plus „getrennt seit …“. Die Vorschläge der getrennten Quelle tragen „Ignoriert · Quelle getrennt“ als Text.
- Karte: Die getrennte Karte hat denselben Aufbau wie die bestehenden Quellenkarten (Überschrift, Angaben, Umriss-Knopf, Link). „Quelle trennen“ ist ein Umriss-Knopf und nicht rot. Auf Desktop sitzt das Raster mit zwei Spalten ohne Überlauf (desktop-hell 01, 07).
- Fokus: Nach dem Trennen landet der Fokus über `Message focus` auf der Rückmeldung. Beim Abbrechen kehrt der Dialog zum auslösenden Knopf zurück.
- Offline und Sprachen: Es kommen keine neuen externen Ressourcen hinzu. Texte brechen um (`break-words`, `flex-wrap`). Ein Beleg für Finnisch oder Chinesisch fehlt, ist aber bei diesem Aufbau nicht kritisch.

Urteil: OK
