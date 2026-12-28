-- The queries of the demo account's sample data (internal/demo), which is
-- born with a history: the dates and the status are given, not the defaults.

-- name: SeedDelivery :one
INSERT INTO deliveries (
    carrier_id, tracking_code, recipient_name, recipient_email, recipient_phone,
    address, postal_code, street, number, complement, district, city, state,
    latitude, longitude, driver_id, status, created_at, updated_at, completed_at
) VALUES (
    sqlc.arg('carrier_id'), sqlc.arg('tracking_code'), sqlc.arg('recipient_name'),
    sqlc.arg('recipient_email'), sqlc.arg('recipient_phone'), sqlc.arg('address'),
    sqlc.arg('postal_code'), sqlc.arg('street'), sqlc.arg('number'), sqlc.arg('complement'),
    sqlc.arg('district'), sqlc.arg('city'), sqlc.arg('state'), sqlc.narg('latitude'),
    sqlc.narg('longitude'), sqlc.narg('driver_id'), sqlc.arg('status'),
    sqlc.arg('created_at'), sqlc.arg('updated_at'), sqlc.narg('completed_at')
)
RETURNING *;

-- SeedDeliveryEvent records a past event already marked as published, so the
-- relay never sends a notification about it.
-- name: SeedDeliveryEvent :exec
INSERT INTO delivery_events (delivery_id, status, note, created_by, created_at, published_at)
VALUES (
    sqlc.arg('delivery_id'), sqlc.arg('status'), sqlc.narg('note'), sqlc.arg('created_by'),
    sqlc.arg('created_at')::timestamptz, sqlc.arg('created_at')::timestamptz
);
