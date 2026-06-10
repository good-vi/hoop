package modelsbootstrap

import (
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/hoophq/hoop/common/log"
	migrationfiles "github.com/hoophq/hoop/gateway/migrations"
	"github.com/hoophq/hoop/gateway/models"
	"github.com/hoophq/hoop/gateway/models/bootstrap/migrations"
	_ "github.com/lib/pq"
)

// MigrateDB applies the SQL migrations embedded in the binary
// (gateway/migrations) against postgresURI.
func MigrateDB(postgresURI string) error {
	src, err := iofs.New(migrationfiles.FS, ".")
	if err != nil {
		return fmt.Errorf("failed loading embedded migrations, err=%v", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, postgresURI)
	if err != nil {
		return fmt.Errorf("failed initializing db migration, err=%v", err)
	}
	// Release the migration connection when done: leaving it open leaks a
	// connection and deadlocks single-session backends (embedded PGlite).
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			log.Warnf("failed closing db migration handles, source-err=%v, db-err=%v", srcErr, dbErr)
		}
	}()
	ver, dirty, err := m.Version()
	if err != nil && err != migrate.ErrNilVersion {
		return fmt.Errorf("failed obtaining db migration version, err=%v", err)
	}
	if dirty {
		return fmt.Errorf("database is in a dirty state, requires manual intervention to fix it")
	}
	log.Debugf("loaded migration version=%v, is-nil-version=%v", ver, err == migrate.ErrNilVersion)
	err = m.Up()
	switch err {
	case migrate.ErrNilVersion, migrate.ErrNoChange, nil:
		log.Debugf("processed db migration with success, nochange=%v", err == migrate.ErrNoChange)
	default:
		// It usually happens when there's the last number is above
		// the local migration files. Let it proceed to be able to rollback
		// to previous versions
		if strings.HasPrefix(err.Error(), "no migration found for version") {
			log.Warn(err)
			break
		}
		return fmt.Errorf("failed running db migration, err=%v", err)
	}

	return nil
}

func RunGolangMigrations() error {
	log.Debug("running golang migration scripts!")

	// Run RunbooksV2 migration
	err := migrations.RunRunbooksV2()
	if err != nil {
		return fmt.Errorf("failed running RunbooksV2 migration, err=%v", err)
	}

	return nil
}

// AddDefaultRunbooks creates default runbook configurations for all organizations
// that don't have one yet.
func AddDefaultRunbooks() error {
	orgs, err := models.ListAllOrganizations()
	if err != nil {
		log.Infof("failed listing organizations: %v", err)
		// continue even if we fail to list organizations
		return nil
	}

	for _, org := range orgs {
		_, err := models.CreateDefaultRunbookConfiguration(models.DB, org.ID)
		if err != nil {
			log.Infof("failed creating default runbook for org %s: %v", org.ID, err)
		}
	}

	return nil
}
