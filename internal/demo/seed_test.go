package demo_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Victor-Novakoski/rastreia/internal/auth"
	"github.com/Victor-Novakoski/rastreia/internal/delivery"
	"github.com/Victor-Novakoski/rastreia/internal/demo"
	"github.com/Victor-Novakoski/rastreia/internal/route"
	"github.com/Victor-Novakoski/rastreia/internal/store"
	"github.com/Victor-Novakoski/rastreia/internal/testdb"
	"github.com/Victor-Novakoski/rastreia/internal/user"
)

// startUp does what the API does when it starts.
func startUp(t *testing.T, pool *pgxpool.Pool) user.User {
	t.Helper()
	ctx := context.Background()
	owner, created, err := user.NewService(store.New(pool)).EnsureDemoCarrier(ctx, user.CreateInput{
		Name: "Admin", Email: "admin@example.com", Password: "admin12345",
	})
	require.NoError(t, err)
	if created {
		require.NoError(t, demo.Seed(ctx, pool, owner.CarrierID, owner.ID))
	}
	return owner
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) (n int) {
	t.Helper()
	require.NoError(t, pool.QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func TestSeed(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	owner := startUp(t, pool)
	startUp(t, pool)

	carrier := owner.CarrierID
	assert.Equal(t, 1, count(t, pool, "SELECT count(*) FROM carriers"))
	assert.Equal(t, 2, count(t, pool, "SELECT count(*) FROM users WHERE role = 'driver' AND carrier_id = $1", carrier))
	assert.Equal(t, 14, count(t, pool, "SELECT count(*) FROM deliveries"), "the second start adds nothing")
	assert.Zero(t, count(t, pool, "SELECT count(*) FROM deliveries WHERE carrier_id <> $1", carrier))
	assert.Zero(t, count(t, pool, "SELECT count(*) FROM routes WHERE carrier_id <> $1", carrier))
	assert.Zero(t, count(t, pool, "SELECT count(*) FROM delivery_events WHERE published_at IS NULL"))
	assert.Zero(t, count(t, pool, `
		SELECT count(*) FROM deliveries d
		JOIN LATERAL (SELECT status, created_at FROM delivery_events
			WHERE delivery_id = d.id ORDER BY created_at DESC, id DESC LIMIT 1) e ON true
		WHERE e.status <> d.status OR e.created_at <> d.updated_at
		   OR d.created_at <> (SELECT min(created_at) FROM delivery_events WHERE delivery_id = d.id)
		   OR d.created_at < now() - interval '20 days' OR d.updated_at > now()
		   OR (d.status IN ('delivered', 'failed')) <> (d.completed_at IS NOT NULL)`),
		"status and dates agree with the history")

	actor := auth.Claims{UserID: owner.ID, Role: owner.Role, CarrierID: carrier}
	deliveries := delivery.NewService(delivery.NewPGStore(pool))

	list, err := deliveries.List(ctx, carrier, delivery.ListInput{Size: 100})
	require.NoError(t, err)
	require.Len(t, list, 14)
	unassigned, err := deliveries.List(ctx, carrier, delivery.ListInput{Driver: delivery.NoDriver})
	require.NoError(t, err)
	assert.Len(t, unassigned, 2)

	sum, err := deliveries.Summary(ctx, carrier)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{
		delivery.StatusPending: 3, delivery.StatusPickedUp: 2, delivery.StatusInTransit: 3,
		delivery.StatusDelivered: 5, delivery.StatusFailed: 1,
	}, sum.ByStatus)
	assert.EqualValues(t, 2, sum.Unassigned)

	for _, d := range list {
		track, err := deliveries.Track(ctx, d.TrackingCode)
		require.NoError(t, err)
		assert.Equal(t, user.DemoCarrier, track.CarrierName)
		assert.Equal(t, d.Status, track.Events[len(track.Events)-1].Status)
	}

	drivers, err := user.NewService(store.New(pool)).ListDrivers(ctx, carrier)
	require.NoError(t, err)
	require.Len(t, drivers, 2)
	routes := route.NewService(route.NewPGStore(pool), nil)
	today, err := routes.Today(ctx, auth.Claims{UserID: drivers[0].ID, Role: auth.RoleDriver, CarrierID: carrier})
	require.NoError(t, err)
	assert.Equal(t, 6, today.TotalPackages)
	require.Len(t, today.Stops, 6)
	assert.Equal(t, delivery.StatusDelivered, today.Stops[0].Packages[0].Status)
	completed := today.Stops[0].Packages[0].CompletedAt
	require.NotNil(t, completed)
	zone, err := time.LoadLocation("America/Sao_Paulo")
	require.NoError(t, err)
	assert.Equal(t, today.Date, completed.In(zone).Format(time.DateOnly), "delivered today")

	// Editing checks contact and address: the samples pass what a carrier's
	// own input must pass, and the one-line address is the one the API builds.
	for _, d := range list {
		got, err := deliveries.Update(ctx, actor, d.ID, delivery.UpdateInput{
			RecipientPhone: &d.RecipientPhone, PostalCode: &d.PostalCode,
		})
		require.NoError(t, err, d.RecipientName)
		assert.Equal(t, d.Address, got.Address)
	}
}

func TestSeed_AllOrNothing(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	carrier := testdb.Carrier(t, pool)
	// The second driver's e-mail is taken, so the seed fails halfway.
	owner, err := store.New(pool).CreateUser(ctx, store.CreateUserParams{
		CarrierID: carrier, Name: "Dona", Email: "marina.demo@example.com", PasswordHash: "x", Role: auth.RoleCarrier,
	})
	require.NoError(t, err)

	require.Error(t, demo.Seed(ctx, pool, carrier, owner.ID))
	assert.Equal(t, 1, count(t, pool, "SELECT count(*) FROM users"))
	assert.Zero(t, count(t, pool, "SELECT count(*) FROM deliveries"))
}
