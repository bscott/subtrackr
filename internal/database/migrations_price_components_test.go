package database

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subtrackr/internal/models"
	"subtrackr/internal/repository"
)

// A database from before #185 gains the price components, empty on existing
// rows, and can run the migrations again.
func TestMigrationsAddPriceComponents(t *testing.T) {
	db, err := Initialize(filepath.Join(t.TempDir(), "upgrade.db"))
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })

	require.NoError(t, RunMigrations(db))
	require.NoError(t, db.Exec("ALTER TABLE subscriptions DROP COLUMN price_components").Error)
	require.NoError(t, db.Exec(`INSERT INTO subscriptions (id, name, cost, schedule, status, notes)
		VALUES (3, 'Existing', 1, 'Monthly', 'Paused', 'keep me')`).Error)

	require.NoError(t, RunMigrations(db))
	require.NoError(t, RunMigrations(db), "migrations can run again")

	existing, err := repository.NewSubscriptionRepository(db).GetByID(3)
	require.NoError(t, err)
	assert.Equal(t, "keep me", existing.Notes)
	assert.Empty(t, existing.PriceComponents)
}

// Update copies fields one by one, and the old category text column sends
// writes through hand-built SQL; both must carry the price components.
func TestPriceComponentsCreateAndUpdate(t *testing.T) {
	for name, legacy := range map[string]bool{"current schema": false, "legacy category column": true} {
		t.Run(name, func(t *testing.T) {
			db, err := Initialize(filepath.Join(t.TempDir(), "prices.db"))
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { sqlDB.Close() })
			require.NoError(t, RunMigrations(db))
			if legacy {
				require.NoError(t, db.Exec("ALTER TABLE subscriptions ADD COLUMN category TEXT").Error)
			}

			repo := repository.NewSubscriptionRepository(db)
			first := models.PriceComponents{{Label: "Fresh water", Amount: 2.4, Unit: "m³"}}
			created, err := repo.Create(&models.Subscription{Name: "Water", Cost: 50, Schedule: "Monthly", Status: "Active", PriceComponents: first})
			require.NoError(t, err)
			stored, err := repo.GetByID(created.ID)
			require.NoError(t, err)
			assert.Equal(t, first, stored.PriceComponents)

			second := models.PriceComponents{{Label: "Fresh water", Amount: 2.6, Unit: "m³", ValidFrom: "2027-01-01"}, {Label: "Waste water", Amount: 2.67, Unit: "m³"}}
			stored.PriceComponents = second
			updated, err := repo.Update(stored.ID, stored)
			require.NoError(t, err)
			assert.Equal(t, second, updated.PriceComponents)
			assert.Equal(t, 50.0, updated.Cost)

			updated.PriceComponents = nil
			updated, err = repo.Update(stored.ID, updated)
			require.NoError(t, err)
			assert.Empty(t, updated.PriceComponents)
		})
	}
}
