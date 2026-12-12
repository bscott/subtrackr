package database

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subtrackr/internal/models"
	"subtrackr/internal/repository"
)

// A database from before #170 and #171 gains the customer number, contract
// number and minimum term end, empty on existing rows, and can run the
// migrations again.
func TestMigrationsAddContractDetails(t *testing.T) {
	db, err := Initialize(filepath.Join(t.TempDir(), "upgrade.db"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })

	require.NoError(t, db.AutoMigrate(&models.Category{}, &models.Tag{}))
	require.NoError(t, db.Exec(`CREATE TABLE subscriptions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		cost REAL NOT NULL,
		schedule TEXT NOT NULL,
		status TEXT NOT NULL,
		category_id INTEGER,
		payment_method TEXT, account TEXT, start_date DATETIME, renewal_date DATETIME, cancellation_date DATETIME,
		url TEXT, notes TEXT, usage TEXT, created_at DATETIME, updated_at DATETIME
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO subscriptions (id, name, cost, schedule, status, notes)
		VALUES (3, 'Existing', 1, 'Monthly', 'Paused', 'keep me')`).Error)

	require.NoError(t, RunMigrations(db))
	require.NoError(t, RunMigrations(db), "migrations can run again")

	for _, column := range []string{"customer_number", "contract_number", "minimum_term_end"} {
		var count int64
		require.NoError(t, db.Raw("SELECT COUNT(*) FROM pragma_table_info('subscriptions') WHERE name = ?", column).Scan(&count).Error)
		assert.EqualValues(t, 1, count, column)
	}

	repo := repository.NewSubscriptionRepository(db)
	existing, err := repo.GetByID(3)
	require.NoError(t, err)
	assert.Equal(t, "keep me", existing.Notes)
	assert.Empty(t, existing.CustomerNumber)
	assert.Empty(t, existing.ContractNumber)
	assert.Nil(t, existing.MinimumTermEnd)
}

// The old category text column sends writes through hand-built SQL, which must
// carry these fields too.
func TestContractDetailsOnLegacyCategoryColumnSchema(t *testing.T) {
	db, err := Initialize(filepath.Join(t.TempDir(), "legacy.db"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, RunMigrations(db))
	require.NoError(t, db.Exec("ALTER TABLE subscriptions ADD COLUMN category TEXT").Error)

	repo := repository.NewSubscriptionRepository(db)
	term := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	created, err := repo.Create(&models.Subscription{Name: "Legacy", Cost: 1, Schedule: "Monthly", Status: "Paused",
		CustomerNumber: "K-1", ContractNumber: "V-1", MinimumTermEnd: &term})
	require.NoError(t, err)
	stored, err := repo.GetByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "K-1", stored.CustomerNumber)
	assert.Equal(t, "V-1", stored.ContractNumber)
	require.NotNil(t, stored.MinimumTermEnd)
	assert.True(t, stored.MinimumTermEnd.Equal(term))

	stored.CustomerNumber = "K-2"
	stored.ContractNumber = ""
	stored.MinimumTermEnd = nil
	updated, err := repo.Update(stored.ID, stored)
	require.NoError(t, err)
	assert.Equal(t, "K-2", updated.CustomerNumber)
	assert.Empty(t, updated.ContractNumber)
	assert.Nil(t, updated.MinimumTermEnd)
}

// On the current schema an edit keeps the fields too; Update copies fields
// one by one, so a missing copy would silently drop them.
func TestUpdateKeepsContractDetails(t *testing.T) {
	db, err := Initialize(filepath.Join(t.TempDir(), "current.db"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, RunMigrations(db))

	repo := repository.NewSubscriptionRepository(db)
	term := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	created, err := repo.Create(&models.Subscription{Name: "Current", Cost: 1, Schedule: "Monthly", Status: "Paused",
		CustomerNumber: "K-1", ContractNumber: "V-1", MinimumTermEnd: &term})
	require.NoError(t, err)

	created.CustomerNumber, created.ContractNumber = "K-2", "V-2"
	changed := term.AddDate(0, 1, 0)
	created.MinimumTermEnd = &changed
	updated, err := repo.Update(created.ID, created)
	require.NoError(t, err)
	assert.Equal(t, "K-2", updated.CustomerNumber)
	assert.Equal(t, "V-2", updated.ContractNumber)
	require.NotNil(t, updated.MinimumTermEnd)
	assert.True(t, updated.MinimumTermEnd.Equal(changed))
}
