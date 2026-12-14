# Finanzen F9: Vereinskasse meldet sich in der Menügruppe „Finanzen“ an

## Ziel
Die Kern-Menügruppe „Finanzen“ (K-F1) hat das Anker-Modul `finanzen`, aber `finanzen` meldet noch keine Seite an. Deshalb können Beiträge, Spenden und Ehrenamt (B9, S7, EA7) im gemeinsamen Menü nicht auf die Kasse verlinken. Nach F9 meldet `finanzen` seine Startseite in der Gruppe an und baut `<vos-nav group="finanzen">` ein. Die Mindest-Kernversion steht fest und ist dokumentiert. Dann reicht in jedem weiteren Gruppenmodul eine Manifest-Änderung.

## Umfang
- `modules/finanzen/module.json`: Version **2026.11.19**. Neu ist `provides.group: {"id": "finanzen", "pages": [{"path": "/", "label": {"de": "Kassenbuch", "en": "Cash book"}, "icon": "list", "order": 10}]}`.
  - **Nur eine Seite:** Der Kern prüft keine Rechte einzelner Seiten (sdk/topbar.md). Jede Person, die das Modul sieht, bekommt also alle Gruppenseiten. „Buchen“ braucht `finanzen.buchen`, „Einrichten“ braucht `finanzen.einrichten`, und „Übersicht“ ist für `finanzen.teilkasse` ausgeblendet (F3c-ii). Nur das Kassenbuch können alle öffnen. Die übrigen Seiten bleiben eigene Kinder im Menü, wie bisher nach Rechten gefiltert.
- **`core.ledger.read` kommt erst mit F8 ins Manifest, nicht in F9** (Abweichung von konzept-finanzen 3.1, Begründung):
  1. F9 enthält keinen Code, der das Recht nutzt. Ein ungenutztes Recht widerspricht der Datensparsamkeit (Leitplanke 5). Außerdem dürfte ein kompromittiertes `finanzen` damit schon die pseudonymen Einzelposten künftiger Quellen lesen.
  2. Der Zustimmungsdialog würde eine Funktion beschreiben, die es noch nicht gibt.
  3. Eine zweite Zustimmung entsteht nicht: `finanzen` ist noch in keinem Release mit Pin (nicht in `packaging/module-images.json`). Kommen F9 und F8 in dasselbe Release (Ziel), stimmt die Administration einmal zu. Kommt F9 allein heraus, kostet F8 eine zweite Zustimmung. Das ist der ehrlichere Weg.
  - `docs/konzept-finanzen.md` 3.1 und die Tabelle (F9, F8) werden entsprechend angepasst.
- `web/finanzen/src/components/app-nav.tsx`: `<vos-nav group="finanzen">` (JSX-Typ um `group` ergänzt). Die eigenen Kinder bleiben unverändert. Das Kind `/` hat dieselbe Adresse wie die Gruppenseite. Es fällt weg und gibt `aria-current` weiter (sdk/nav.md).
- **Mindest-Kernversion:** Ein Manifest-Feld dafür gibt es nicht. Es wird hier auch nicht eingeführt, denn das wäre Kern- und Schema-Arbeit (siehe „Später“). Ein Kern ohne K-F1 lehnt `provides.group` ab (`provides` hat `additionalProperties: false`). Mindest-Kernversion ist deshalb das erste Release mit K-F1 (Commit a80fe34a), also das erste nach 2026.11.14.
  - `modules/finanzen/README.md` bekommt einen Abschnitt „Menügruppe und Kernversion“. Er nennt die Gruppenseite, die Pflicht `<vos-nav group>`, die Mindest-Kernversion und den Satz für den Release-Hinweis.
  - Der Build-Bericht nennt denselben Satz für den Release-Hinweis und für den Backlog-Eintrag.
- **Browserprüfung:** Der Job baut erst nach dem Merge von `kern-kf1-gruppe-fixture-e5a9`. Hat diese Korrektur die Fixture `sdk/testdata/group/finanzen.json` für den Fall „geprüftes Modul ist `finanzen`“ ersetzt oder ausgeblendet, prüft `sdk/group` dann das echte Manifest. Ablauf und Fixture werden nur angepasst, soweit das echte `provides.group` sie bricht.
  - Neuer Ablauf `web/e2e/flows/finanzen/gruppe.spec.ts`.

## Nicht im Umfang
- `core.ledger.read`, Eingangskorb, Aufrufe von `/api/v1/module/ledger` (F8).
- `provides.group` in `beitraege`, `spenden` und `ehrenamt` (B9, S7, EA7). Diese Module bleiben hier unverändert: Laut Konzept 3.2 bündeln B9, S7 und EA7 Gruppe, `provides.ledger` und Rollenvorschläge, damit jedes Modul nur **eine** Zustimmung braucht. `beitraege` ist veröffentlicht. Jede Änderung an `provides` braucht dort beim Update eine Zustimmung (docs/supervisor.md), auch wenn sie additiv ist. Eine vorgezogene Gruppen-Anmeldung würde also eine zweite Zustimmung erzwingen.
- Signierter Katalog `format: 2`, Paket-Installation (K-F2).
- Änderungen am Kern, am Schema und an `packaging/`.

## Akzeptanzkriterien
1. `vos module validate modules/finanzen/module.json` ist grün. Das Manifest hat Version `2026.11.19`, `provides.group` mit genau der Seite `/` aus „Umfang“, und `permissions` ist unverändert.
2. Ein Vitest liest `modules/finanzen/module.json` und prüft, dass `label.de`/`label.en` der Gruppenseite gleich `nav.ledger` in `de.json`/`en.json` sind und das Symbol gleich dem Symbol von `/` in `NAV_ITEMS` ist. So weicht die Beschriftung nicht ab, je nachdem ob das Menü die Gruppe kennt oder nicht.
3. Vitest: `vos-nav` trägt auf jeder Seite der App `group="finanzen"`, auch auf Einrichten, Zählen und der Seite „Kein Zugriff“, soweit dort ein Menü gezeigt wird. Die Liste der Kinder ist unverändert, mit Kassenwart-Rechten `Kassenbuch, Buchen, Übersicht, Einrichten`.
4. Vitest: Mit Gruppendaten (Ereignis `vos-topbar-groups`, nur die Seite von `finanzen`) zeigt das Menü dieselben vier Einträge in derselben Reihenfolge. Auf `/count` ist „Kassenbuch“ aktiv.
5. Browserprüfung `./scripts/browsercheck --module finanzen` ist grün (Exit 0), einschließlich `sdk/group` und dem neuen Ablauf `finanzen/gruppe`. Dieser Ablauf prüft bei 360 px und am Desktop:
   - kein `console.warn` mit „menu group“,
   - Menüeinträge wie in AK 3,
   - die Kachel „Vereinskasse“ im Raster bleibt einzeln, denn die Gruppe hat nur ein sichtbares Modul.

   Liefert der Testkern nach e5a9 zusätzlich ein zweites Gruppenmodul aus, prüft der Ablauf stattdessen: Kachel „Finanzen“ im Raster, im Menü der Kasse erst „Kassenbuch“, dann die fremde Seite.
6. `./scripts/browsercheck` (Standardmodul) und `--module spenden` bleiben grün.
7. `modules/finanzen/README.md` nennt Gruppenseite, Mindest-Kernversion („erstes Release mit K-F1, nach 2026.11.14“) und warum nur eine Seite. `docs/konzept-finanzen.md` 3.1 nennt `core.ledger.read` ab F8, die Tabelle ebenso.
8. `sdk/nav.md`: Die Checkliste bleibt allgemein. Ein Beispiel darf `finanzen` als umgesetzt nennen. Inhaltlich ändert sich nichts am Vertrag.
9. `./scripts/check` ist grün (`# skipped 0`).

## Sicherheit & Datenschutz
- Keine neuen Rechte, keine neue Kern-Berechtigung, keine personenbezogenen Daten, keine Migration, kein neuer Eintrag in `/vos/records`.
- Gruppenseiten bekommt jede Person, die `finanzen` sieht. Deshalb meldet `finanzen` nur eine Seite an, die mit jedem Modulrecht zugänglich ist. Die Rechte prüft weiter das Modul selbst.
- Durch `groups` sehen andere Module im Browser des Kontos, dass `finanzen` installiert ist. Das ist seit K-F1 in sdk/topbar.md offengelegt. Neu ist nur die Adresse `/` des Moduls, die sie über `modules` ohnehin kennen.
- Ein Update von `finanzen` mit dieser Änderung ändert `provides`. Bei einer installierten Vorversion braucht es deshalb die Zustimmung der Administration. Das ist gewollt.

## Bedienung
Nach F9 allein **sieht niemand etwas Neues**. Die Gruppe erscheint im Raster erst, wenn das Konto Seiten aus mindestens zwei Modulen der Gruppe sieht. Das Menü der Kasse zeigt dieselben Einträge. Sichtbar wird F9 erst mit B9 oder S7: Dann gibt es im Raster die Kachel „Finanzen“, und in deren Menü steht „Kassenbuch“ an erster Stelle. Keine neuen Texte. Die Beschriftung im Manifest entspricht `nav.ledger` (de/en).

## Vorbild
Home Assistant, Bereiche/Dashboards: Integrationen melden Einträge an, die Gruppierung legt der Kern fest. Wir übernehmen „Kern bestimmt Gruppen, Module liefern nur Einträge“.

## Später
- Maschinenlesbare Mindest-Kernversion (etwa `requires.core` im Manifest, Prüfung in Supervisor und Katalog). Das ist ein Kern-Job, sinnvoll zusammen mit Katalog `format: 2` (K-F2).
- F8: `core.ledger.read` zusammen mit dem Eingangskorb. B9, S7, EA7: Gruppenseiten der Nebenbücher, je 1–2 Seiten. Wenn alle vier Module angemeldet sind, auf mehr als 5 Ziele achten („Mehr“): Eigene Kinder der Kasse könnten dann unter „Mehr“ rutschen. Das wird im ersten Job mit drei Modulen geprüft.
