# Code-Review Runde 2
Prüfungen: ./scripts/check – grün; go test -count=1 ./core/cmd/vos/ ./core/internal/departments/ ./core/cmd/vos-core/ – grün
## Befunde
1. [niedrig] core/cmd/vos/client.go (bareForbidden) – Der Text ist lang, gilt aber für alle baren 403 (auch Rechteausweitung); die Bereichsangabe kann dort verwirren → akzeptabel, da der Kern bewusst keinen Grund nennt.
2. [niedrig] core/cmd/vos/members.go – `--department` ohne gültige Id wird erst vom Kern geprüft; ausreichend → keine Änderung nötig.

Geprüft: `--department`/`--fee-type` landen als `department_id`/`fee_type_id` im Body; `--fee-type` ohne `--department` ergibt Exit 2; `fields.department_id=required` wird über `fieldCode` zu `errDepartmentRequired` (Test vorhanden). `checkFeeType` erhält `sc` an allen drei Aufrufstellen (add für Add/AddNewTx, UpdateMembership, ChangeFee); Beitragsart außerhalb → `unknown`, innerhalb des Bereichs weiter `other_department`, vereinsweit unverändert; Tests in scope_test.go und scoped_write_wiring_test.go decken das ab.
Urteil: OK
