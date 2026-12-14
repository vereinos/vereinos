# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); stattdessen gezielt:
- `pnpm --filter imkerei test`: 1412/1412 grün
- `pnpm --filter app test`: 888/888 grün
- `pnpm --filter imkerei typecheck`, `pnpm --filter app typecheck`: beide grün
- `grep -n "useForm\|z.object" web/imkerei/src/components/plan-next.tsx`: kein Treffer (AK3)

## Befunde
Keine. Stichproben zu allen Akzeptanzkriterien:

- AK1/AK2 (i18n-Last): `web/imkerei/src/i18n.test.tsx` und `web/app/src/i18n.test.tsx` / `admin-modules-manage.test.tsx` rufen nach jedem `renderApp` in einer Schleife `unmountAll()`; die Prüfungen stehen jeweils direkt nach dem jeweiligen Render, bevor der nächste startet, und sind inhaltlich identisch zu vorher (nur verschoben, keine entfernt/abgeschwächt).
- AK3 (`DayForm`/`plan-next.tsx`): `grep` findet nichts, `components/day-form.tsx` trägt `daySchema`/`useForm`, `plan-next.tsx` nutzt nur noch `DayForm`. `planning.test.tsx`, `plan-offline.test.tsx`, `record-prefill.test.tsx` sind laut Diff unverändert. `day-form.test.tsx` deckt Karte „Planen“ vor „Jetzt nicht“ und `validation.notPast` ab.
- AK4 (`ifOpen`): `inspection-form.tsx` sendet `ifOpen: true` nur im Zweig „record ohne planned“ (PATCH über `/edit`-Route), der `planned`-Zweig läuft weiterhin über `planRecordCommand` (`/record`, ebenfalls `ifOpen`). `day-form.test.tsx` prüft beide Pfade sowie 409 ohne Navigation.
- AK5 (`MAX_CELLS`): `lib/layout.ts`/`layout.test.ts` decken alle vier geforderten Fälle plus zwei Grenzfälle ab; Implementierung baut im verdichteten Fall die Zellen direkt aus den belegten Plätzen (kein O(rows×cols)-Durchlauf bis 1000×1000).
- AK6 (Vorbelegung „Neue Durchsicht“): `useCarried` lädt die Historie je Volk nur einmal (Ref-Cache), `create-prefill.test.tsx` deckt 10-Tage-Fall, Leeren, >90 Tage/keine/nur Planung, `state.from`, stummes Modul→Gerät, offline und i18n (de/en) ab; ein Test belegt explizit, dass Speichern die Liste nicht erneut lädt.
- AK7 (Knopf bei stummem Server): `overview.test.tsx`/`batch-due.test.tsx` prüfen Status 0 mit und ohne Schnappschuss, sowohl auf der Übersicht als auch auf der Stand-Seite.
- Die im `build.md` dokumentierte Abweichung von Spec Punkt 6 (zusätzliches `fromDevice` auch über `ApiaryDue`/`Due`/`OfflineOverview`, nicht nur `OfflineDue`) ist nachvollziehbar begründet (AK7 verlangt den Test auch für die Übersicht) und durch Tests für beide Pfade abgedeckt.
- Keine Testabschwächung festgestellt: Verschobene `expect`-Aufrufe in den i18n-Tests sind wortgleich, keine Assertion wurde entfernt, gelockert oder durch ein schwächeres `toBeTruthy()`/Snapshot ersetzt.
- Umfang (≈850 statt ≤600 Zeilen) ist im `build.md` nachvollziehbar durch neue Testdateien und Verschiebungen (keine neuen Prüfungen) begründet; Produktcode liegt laut Angabe bei ~200 Zeilen netto, was zur Diff-Größe passt.

Urteil: OK
