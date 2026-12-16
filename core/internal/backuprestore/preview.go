package backuprestore

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/version"
)

// Preview is what a person sees before the restore: from manifest.json
// and the copy of core.db, opened read-only. Only numbers of people, never
// names; the name of the club is public anyway (sign-in page).
type Preview struct {
	CreatedAt             time.Time `json:"created_at"`
	ProgramVersion        string    `json:"program_version"`
	SchemaVersion         int       `json:"schema_version"`
	CurrentProgramVersion string    `json:"current_program_version"`
	CurrentSchemaVersion  int       `json:"current_schema_version"`
	ClubName              string    `json:"club_name"`
	Members               int       `json:"members"`
	Accounts              int       `json:"accounts"`
	InboxDocuments        int       `json:"inbox_documents"`
	// SameInstallation: core.key of the backup is that of this core.
	SameInstallation bool `json:"same_installation"`
	// ClubNameRequired: another installation on a fresh core whose backup
	// names its club; apply then needs that name typed in.
	ClubNameRequired bool `json:"club_name_required"`
	// YouExist: the account asking holds both rights in the backup.
	YouExist bool `json:"you_exist"`
	// CanSignIn: at least one account with both rights and a passkey or
	// TOTP; without one, the restore is refused (nobody_can_sign_in).
	CanSignIn bool `json:"can_sign_in"`
	// PreBackup is "ok" when vos-upgrade backs up the core before, "off"
	// without recipients.
	PreBackup string `json:"pre_backup"`
}

// PreBackup values.
const (
	PreBackupOK  = "ok"
	PreBackupOff = "off"
)

// manageRights are the rights a restore needs, and that someone in the
// backup must hold to sign in afterwards and manage the core.
var manageRights = []access.Right{access.ModulesManage, access.AccountsManage}

// staged is what the core learned of a staged backup.
type staged struct {
	preview Preview
	// holders hold both rights in the backup; only their IDs, in memory.
	holders map[string]bool
}

// errOtherInstallation means the backup comes from another installation
// and this core is more than a fresh setup.
var errOtherInstallation = errors.New("backuprestore: the backup is of another installation")

// inspect reads the staged copy in dir: the numbers, who holds both
// rights, and compares core.key and the use of this core.
func (m *Manager) inspect(ctx context.Context, dir string, man backup.Manifest, schema int) (staged, error) {
	p := Preview{CreatedAt: man.CreatedAt.UTC(), ProgramVersion: man.Program, SchemaVersion: schema,
		CurrentProgramVersion: version.Version, CurrentSchemaVersion: store.Latest(), PreBackup: PreBackupOff}
	if backup.RecipientsState(m.opts.Recipients) == backup.RecipientsOK {
		p.PreBackup = PreBackupOK
	}
	key, err := os.ReadFile(filepath.Join(dir, auth.KeyFile))
	if err != nil {
		return staged{}, fmt.Errorf("%w: %v", backup.ErrCorrupt, err)
	}
	p.SameInstallation = len(m.opts.CoreKey) > 0 && subtle.ConstantTimeCompare(key, m.opts.CoreKey) == 1
	if !p.SameInstallation {
		used, err := m.coreInUse(ctx)
		if err != nil {
			return staged{}, err
		}
		if used {
			return staged{}, errOtherInstallation
		}
	}
	st, err := store.OpenReadOnly(ctx, filepath.Join(dir, "core.db"))
	if err != nil {
		return staged{}, fmt.Errorf("%w: %v", store.ErrIntegrity, err)
	}
	defer st.Close()
	db := st.DB()
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM members), (SELECT count(*) FROM accounts)`).Scan(&p.Members, &p.Accounts); err != nil {
		return staged{}, fmt.Errorf("%w: %v", store.ErrIntegrity, err)
	}
	if ok, err := hasTable(ctx, db, "inbox_documents"); err != nil {
		return staged{}, err
	} else if ok {
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM inbox_documents`).Scan(&p.InboxDocuments); err != nil {
			return staged{}, err
		}
	}
	if ok, err := hasTable(ctx, db, "club"); err != nil {
		return staged{}, err
	} else if ok {
		err := db.QueryRowContext(ctx, `SELECT name FROM club WHERE id = 1`).Scan(&p.ClubName)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return staged{}, err
		}
	}
	// A backup of another installation replaces this fresh core only if
	// the person types the name of the club in it. A backup without a
	// name asks for no typing: the fresh confirmation stays, and a fresh
	// core has nothing to lose.
	p.ClubNameRequired = !p.SameInstallation && p.ClubName != ""
	holders, signIn, err := managers(ctx, db)
	if err != nil {
		return staged{}, err
	}
	p.CanSignIn = signIn > 0
	return staged{preview: p, holders: holders}, nil
}

// coreInUse reports whether this core holds more than a fresh setup: a
// member, or a second account besides the first administrator.
func (m *Manager) coreInUse(ctx context.Context) (bool, error) {
	var members, accounts int
	if err := m.opts.Store.DB().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM members), (SELECT count(*) FROM accounts)`).Scan(&members, &accounts); err != nil {
		return false, err
	}
	return members > 0 || accounts > 1, nil
}

// managers returns the accounts of the backup that hold both
// manageRights through roles assigned to them, and how many of them have
// a passkey or TOTP. An account counts while it is not locked, not
// erased, no guest and its member has not left, as far as the schema of
// the backup knows these. admin holds every right; roles through groups
// do not count, so the answer errs on the safe side.
func managers(ctx context.Context, db *sql.DB) (map[string]bool, int, error) {
	where := ""
	for _, c := range []struct{ col, cond string }{
		{"disabled_at", " AND a.disabled_at IS NULL"},
		{"member_erased_at", " AND a.member_erased_at IS NULL"},
		{"kind", " AND a.kind = 'regular'"},
		{"member_id", " AND (a.member_id IS NULL OR EXISTS (SELECT 1 FROM members m WHERE m.id = a.member_id AND m.left_on IS NULL))"},
	} {
		ok, err := hasColumn(ctx, db, "accounts", c.col)
		if err != nil {
			return nil, 0, err
		}
		if ok {
			where += c.cond
		}
	}
	factor := `EXISTS (SELECT 1 FROM passkeys p WHERE p.account_id = a.id)`
	if ok, err := hasTable(ctx, db, "totp"); err != nil {
		return nil, 0, err
	} else if ok {
		factor += ` OR EXISTS (SELECT 1 FROM totp t WHERE t.account_id = a.id)`
	}
	rows, err := db.QueryContext(ctx, `SELECT a.id, r.role_id, coalesce(rr."right", ''), `+factor+`
		FROM accounts a
		JOIN role_assignments r ON r.principal_id = a.id
		LEFT JOIN role_rights rr ON rr.role_id = r.role_id AND rr."right" IN (?, ?)
		WHERE 1 = 1`+where, string(manageRights[0]), string(manageRights[1]))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	held := map[string]map[access.Right]bool{}
	withFactor := map[string]bool{}
	for rows.Next() {
		var id, role, right string
		var f bool
		if err := rows.Scan(&id, &role, &right, &f); err != nil {
			return nil, 0, err
		}
		if held[id] == nil {
			held[id] = map[access.Right]bool{}
		}
		if role == adminRole {
			for _, r := range manageRights {
				held[id][r] = true
			}
		}
		if right != "" {
			held[id][access.Right(right)] = true
		}
		withFactor[id] = f
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	holders := map[string]bool{}
	signIn := 0
	for id, rs := range held {
		if len(rs) < len(manageRights) {
			continue
		}
		holders[id] = true
		if withFactor[id] {
			signIn++
		}
	}
	return holders, signIn, nil
}

// adminRole is the built-in role that holds every right (roles.AdminRole);
// the backup may predate the roles package of this program.
const adminRole = "admin"

func hasTable(ctx context.Context, db *sql.DB, name string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = ?`, name).Scan(&n)
	return n > 0, err
}

func hasColumn(ctx context.Context, db *sql.DB, table, column string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&n)
	return n > 0, err
}
