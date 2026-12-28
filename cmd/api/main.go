package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Victor-Novakoski/rastreia/internal/auth"
	"github.com/Victor-Novakoski/rastreia/internal/config"
	"github.com/Victor-Novakoski/rastreia/internal/database"
	"github.com/Victor-Novakoski/rastreia/internal/delivery"
	"github.com/Victor-Novakoski/rastreia/internal/demo"
	"github.com/Victor-Novakoski/rastreia/internal/notify"
	"github.com/Victor-Novakoski/rastreia/internal/push"
	"github.com/Victor-Novakoski/rastreia/internal/realtime"
	"github.com/Victor-Novakoski/rastreia/internal/retention"
	"github.com/Victor-Novakoski/rastreia/internal/route"
	"github.com/Victor-Novakoski/rastreia/internal/server"
	"github.com/Victor-Novakoski/rastreia/internal/store"
	"github.com/Victor-Novakoski/rastreia/internal/user"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := database.Migrate(cfg.DatabaseURL); err != nil {
		return err
	}
	pool, err := database.Connect(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	queries := store.New(pool)
	tokens := auth.NewTokens(cfg.JWTSecret, cfg.JWTTTL)
	users := user.NewService(queries)
	// Without Redis everything stays in memory, which is right for one instance.
	var (
		rdb    redis.UniversalClient
		broker realtime.Broker = realtime.NewLocal()
		guard  auth.Guard      = auth.NewLoginGuard()
	)
	if cfg.RedisURL != "" {
		opts, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			return fmt.Errorf("REDIS_URL: %w", err)
		}
		client := redis.NewClient(opts)
		defer func() { _ = client.Close() }()
		if err := client.Ping(ctx).Err(); err != nil {
			return fmt.Errorf("redis: %w", err)
		}
		if broker, err = realtime.NewRedis(ctx, client); err != nil {
			return fmt.Errorf("redis: %w", err)
		}
		rdb, guard = client, auth.NewRedisGuard(client)
	}
	deliveries := delivery.NewService(delivery.NewPGStore(pool)).WithPublisher(broker)
	live := realtime.NewServer(ctx, broker, realtime.Options{Origins: cfg.AllowedOrigins()})
	if cfg.RabbitMQURL != "" {
		pub := notify.NewPublisher(cfg.RabbitMQURL)
		defer pub.Close()
		go notify.NewRelay(pool, pub).Run(ctx)
	}

	if cfg.EmbedWorker {
		workerCfg, err := config.LoadWorker()
		if err != nil {
			return err
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			if err := notify.NewWorkerFromConfig(workerCfg, pool).Run(ctx); err != nil {
				slog.Error("embedded worker stopped", "err", err)
			}
		}()
		// Runs before pool.Close: the message in hand still needs the database.
		defer func() {
			stop()
			<-done
		}()
	}

	go retention.NewJob(queries, time.Duration(cfg.RetentionDays)*24*time.Hour).Run(ctx)

	var pushes *push.Handler
	if cfg.VAPIDPublicKey != "" {
		pushes = push.NewHandler(push.NewService(deliveries, queries), cfg.VAPIDPublicKey)
	}

	if cfg.AdminEmail != "" {
		owner, created, err := users.EnsureDemoCarrier(ctx, user.CreateInput{
			Name: cfg.AdminName, Email: cfg.AdminEmail, Password: cfg.AdminPassword,
		})
		if err != nil {
			return err
		}
		// The sample data is a convenience: without it the API still serves.
		if created {
			if err := demo.Seed(ctx, pool, owner.CarrierID, owner.ID); err != nil {
				slog.Error("demo seed", "err", err)
			}
		}
	}

	authHandler := auth.NewHandler(queries, tokens, guard,
		auth.NewSessions(queries, cfg.RefreshTTL),
		auth.CookieOptions{AllowedOrigins: cfg.AllowedOrigins()})
	routes := server.New(server.Deps{
		Tokens:     tokens,
		Auth:       authHandler,
		Users:      user.NewHandler(users, authHandler),
		Deliveries: delivery.NewHandler(deliveries),
		Routes:     route.NewHandler(route.NewService(route.NewPGStore(pool), deliveries)),
		Live:       delivery.NewLiveHandler(deliveries, live, tokens),
		Push:       pushes,
		Ready: func(r *http.Request) error {
			if err := pool.Ping(r.Context()); err != nil {
				return fmt.Errorf("database: %w", err)
			}
			if rdb != nil {
				if err := rdb.Ping(r.Context()).Err(); err != nil {
					return fmt.Errorf("redis: %w", err)
				}
			}
			return nil
		},
		Options: server.Options{
			Production:     cfg.IsProduction(),
			CORSOrigins:    cfg.AllowedOrigins(),
			TrustProxy:     cfg.TrustProxy,
			ClientIPHeader: cfg.ClientIPHeader,
			Redis:          rdb,
		},
	})
	var handler http.Handler = routes
	if cfg.WebDir != "" {
		if handler, err = server.WithWeb(routes, cfg.WebDir, cfg.IsProduction()); err != nil {
			return err
		}
	}
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("api listening", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
