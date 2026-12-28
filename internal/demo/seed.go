// Package demo fills the demo carrier with sample drivers, deliveries and a
// route, so whoever tries the project does not start with an empty panel.
package demo

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"
	_ "time/tzdata" // the route's day is Brazil's, whatever the server's zone

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Victor-Novakoski/rastreia/internal/auth"
	"github.com/Victor-Novakoski/rastreia/internal/delivery"
	"github.com/Victor-Novakoski/rastreia/internal/store"
)

// Seed adds the sample data to a carrier that has just been created, in one
// transaction: all of it or nothing. ownerID is who runs the carrier. It is
// not meant to run twice on the same carrier.
func Seed(ctx context.Context, pool *pgxpool.Pool, carrierID, ownerID int64) error {
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return err
	}
	now := time.Now().In(zone)

	// Hashing is slow on purpose, so it happens before the transaction.
	hashes := make([]string, len(drivers))
	for i := range hashes {
		// Nobody knows this password: who tries the demo adds their own driver.
		if hashes[i], err = auth.HashPassword(rand.Text()); err != nil {
			return err
		}
	}

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := store.New(pool).WithTx(tx)
		ids := make([]int64, len(drivers))
		for i, d := range drivers {
			u, err := q.CreateUser(ctx, store.CreateUserParams{
				CarrierID: carrierID, Name: d.name, Email: d.email,
				PasswordHash: hashes[i], Role: auth.RoleDriver,
			})
			if err != nil {
				return fmt.Errorf("driver: %w", err)
			}
			ids[i] = u.ID
		}

		var inRoute []int64
		for i, s := range samples(now) {
			id, err := insert(ctx, q, carrierID, ownerID, ids, i, s, now)
			if err != nil {
				return fmt.Errorf("delivery %d: %w", i+1, err)
			}
			if s.inRoute {
				inRoute = append(inRoute, id)
			}
		}
		return load(ctx, q, carrierID, ids[first], inRoute, now)
	})
}

// insert writes one sample with its history and returns the delivery's id.
func insert(ctx context.Context, q *store.Queries, carrierID, ownerID int64, driverIDs []int64, n int, s sample, now time.Time) (int64, error) {
	code, err := delivery.NewTrackingCode()
	if err != nil {
		return 0, err
	}
	var driverID *int64
	if s.driver != none {
		driverID = &driverIDs[s.driver]
	}
	p := s.place
	line := p.street + ", " + p.number
	created := now.Add(-s.history[0].ago)
	last := s.history[len(s.history)-1]
	updated := now.Add(-last.ago)
	var completed *time.Time
	if last.status == delivery.StatusDelivered || last.status == delivery.StatusFailed {
		completed = &updated
	}

	d, err := q.SeedDelivery(ctx, store.SeedDeliveryParams{
		CarrierID:      carrierID,
		TrackingCode:   code,
		RecipientName:  s.name,
		RecipientEmail: s.email,
		// Obviously made up, but in a valid format.
		RecipientPhone: fmt.Sprintf("119000000%02d", n+1),
		Address:        fmt.Sprintf("%s - %s, São Paulo - SP, %s-%s", line, p.district, p.postalCode[:5], p.postalCode[5:]),
		PostalCode:     p.postalCode,
		Street:         p.street,
		Number:         p.number,
		District:       p.district,
		City:           "São Paulo",
		State:          "SP",
		Latitude:       &p.lat,
		Longitude:      &p.lng,
		DriverID:       driverID,
		Status:         last.status,
		CreatedAt:      created,
		UpdatedAt:      updated,
		CompletedAt:    completed,
	})
	if err != nil {
		return 0, err
	}
	for _, step := range s.history {
		// The carrier creates the delivery; the driver moves it along.
		by := ownerID
		if step.status != delivery.StatusPending && driverID != nil {
			by = *driverID
		}
		var note *string
		if step.note != "" {
			note = &step.note
		}
		if err := q.SeedDeliveryEvent(ctx, store.SeedDeliveryEventParams{
			DeliveryID: d.ID, Status: step.status, Note: note, CreatedBy: &by, CreatedAt: now.Add(-step.ago),
		}); err != nil {
			return 0, err
		}
	}
	return d.ID, nil
}

// load puts the packages in the driver's route of today, in the order given.
func load(ctx context.Context, q *store.Queries, carrierID, driverID int64, deliveryIDs []int64, now time.Time) error {
	y, m, d := now.Date()
	r, err := q.EnsureRoute(ctx, store.EnsureRouteParams{
		CarrierID: carrierID, DriverID: driverID,
		RouteDate: pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("route: %w", err)
	}
	for _, id := range deliveryIDs {
		if _, err := q.AddRouteItem(ctx, store.AddRouteItemParams{RouteID: r.ID, DeliveryID: id}); err != nil {
			return fmt.Errorf("route item: %w", err)
		}
	}
	return nil
}
