# Spec: Imkerei – Aufbewahrungsfrist des Bestandsbuchs ab Jahresende des letzten Eintrags

## Ziel
Die Sperre `medicine_record_holds` (1d-i) rechnet die Frist heute je Eintrag: Datum + 5 Jahre. Nach Vorgabe des Maintainers (2026-10-27) gilt: Aufzeichnungen und zugehörige Erwerbsbelege werden mindestens 5 Jahre aufbewahrt; **die Frist beginnt am Ende des Kalenderjahres, in dem der letzte Eintrag vorgenommen wurde**; danach wird gelöscht.

## Regel
- „Letzter Eintrag“ ist der jüngste Eintrag im Bestandsbuch derselben Halterin bzw. desselben Halters (`owner_sub`): Behandlungen (`TREATMENT` an Völkern ihrer Stände), Erwerb und Korrekturen (`PURCHASE`, `ADJUSTMENT`) ihrer Tierarzneimittel – lebende und gesperrte Einträge zusammen.
- Mit Y = Kalenderjahr (UTC) dieses jüngsten Eintrags endet die Aufbewahrung am **1. Januar Y+6, 00:00 UTC**. Bis dahin bleiben alle gesperrten Einträge dieser Person; danach löscht das Modul sie (beim Start und stündlich, wie heute).
- Sperren beim Löschen (Erase, Stand, Volk endgültig, Ableger mit `force`): gesperrt wird jeder Eintrag, dessen Buch zum Zeitpunkt des Löschens noch nicht abgelaufen ist (nicht mehr „Datum + 5 Jahre > jetzt“ je Eintrag).
- Kommt später ein neuer Eintrag derselben Person dazu (sie führt ihr Buch weiter), verlängert sich die Frist ihrer gesperrten Einträge entsprechend – die Frist wird also beim Löschen ermittelt, nicht beim Sperren fest gespeichert, oder `held_until` wird bei jedem neuen Eintrag und beim Löschen nachgezogen. Wähle die einfachere korrekte Variante und begründe in build.md.

## Umfang
Nur `modules/imkerei/`: `internal/store/holds.go` (und Aufrufer), Tests, `internal/api/vos.go` (`/vos/records`-Texte de/en zur Frist), `README.md` (Abschnitt „Sperre“, Datenarten, `/vos/erase`). Migration nur falls nötig (0010; 0001–0009 nicht ändern). Keine neue Abhängigkeit, keine Kern-Pakete.

## Akzeptanzkriterien
1. Einträge mit jüngstem Eintrag am 2026-03-01 bleiben nach Erase bis 2031-12-31 23:59:59 UTC gesperrt und sind am 2032-01-01 00:00 UTC gelöscht (feste Uhr).
2. Ein Eintrag vom 2020-06-01 wird bei Erase am 2026-10-27 noch gesperrt, wenn die Person einen Eintrag aus 2026 hat (Buch läuft), und erst am 2032-01-01 gelöscht.
3. Hat die Person nur Einträge bis 2020-12-31, wird bei Erase am 2026-10-27 nichts mehr gesperrt (Frist endete am 2026-01-01).
4. Löscht die Halterin ein Volk (Sperre seiner Behandlungen) und trägt danach weiter Behandlungen ein, verlängert sich die Frist der gesperrten Einträge auf das Jahr des neuen Eintrags.
5. `/vos/records` (de/en) und README beschreiben die neue Frist; die Rechtsfrage-Notiz im README wird ersetzt durch: Frist nach Vorgabe des Maintainers (Ende des Kalenderjahres des letzten Eintrags + 5 Jahre, danach Löschung).
6. Bestehende Tests der Sperre angepasst, `./scripts/check` grün, `-race` grün.

## Später
- Bestandsbuch-Ausgabe (1d-ii) zeigt das Fristende je Person an.
