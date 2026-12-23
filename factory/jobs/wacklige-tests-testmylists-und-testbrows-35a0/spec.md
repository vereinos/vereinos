# Wacklige Tests: TestMyLists und TestBrowsercheckCore

Auftrag des Maintainers vom 2026-12-23 (im Wortlaut):

1. Belege je Test zuerst die Ursache und behebe sie dann. Kein automatisches Wiederholen, keine bloß längere Wartezeit, keine schwächere Prüfung.
2. Zeige für beide, dass sie bei einem echten Fehler weiterhin rot werden.
3. Suche in den übrigen Tests nach Prüfungen, die zufällige Bytes oder Kennungen treffen können. Nenne die Funde, bevor dort etwas geändert wird.
4. Ergebnis zeigen. Kein Merge vor dem Ja des Maintainers.

Stellen: `TestMyLists` in `modules/spenden/internal/api/mine_test.go` (sucht „9900“ im ganzen Antworttext; stattdessen die Beträge in den Feldern prüfen, bei Fehler die Antwort ausgeben, Testdaten sind erfunden). `TestBrowsercheckCore` in `core/cmd/vos-testcore` (Vermutung aus dem Review: das Skript räumt auf, bevor `docker logs -f` im Hintergrund das Log geschrieben hat). Frühere Vorbild-Korrektur: `TestKeysEncryptedAndReplacedKey` (a4e2d526f).
