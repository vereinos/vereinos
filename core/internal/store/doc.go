// Package store is the core's own SQLite database (members, roles, audit
// log, ...). Module data lives elsewhere; modules never reach this file.
//
// Open applies the migrations embedded from migrations/NNNN_name.sql, one
// transaction each, forward only. A new feature adds the next numbered file
// and never edits an applied one (Open fails with ErrMigrationChanged).
//
// Conventions for migrations:
//   - Additive only: add tables, columns and indexes; no DROP or RENAME of
//     anything a released binary uses. There are no down migrations; going
//     back means restoring the backup.
//   - Every table is STRICT.
//   - Times are TEXT in UTC, RFC 3339 (time.RFC3339 or time.RFC3339Nano).
//   - No foreign keys or queries to module data; modules have their own
//     databases.
//   - One migration may hold several statements; they run together.
//   - Guard triggers must also cover REPLACE and INSERT OR REPLACE (and
//     UPDATE OR REPLACE): the implicit delete of a conflicting row fires no
//     DELETE trigger (recursive_triggers is off), but foreign key cascades
//     still run. Guard with BEFORE INSERT/UPDATE triggers on the new row.
//
// Deleted data: secure_delete and journal_size_limit(0) remove deleted
// content from the database file and the WAL once a checkpoint has run and
// the next write has reset the WAL. Code that erases personal data and needs
// the bytes gone immediately (e.g. before a file backup) ends with
// Store.Checkpoint, PRAGMA wal_checkpoint(TRUNCATE).
//
// Temporary files: SQLite puts large statement journals, sorting and the
// rebuild of a table into files next to the first database a process opens
// (setTempDir, SQLITE_TMPDIR), because vos-core may run without a /tmp. It
// deletes their names right after opening them. They are not kept in memory
// (temp_store): that would take more than the size of the database, and a
// migration could kill the core on a server with 1 or 2 GB.
package store
