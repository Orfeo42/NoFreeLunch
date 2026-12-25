package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/cashreceipt"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/config"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/health"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/overview"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/server"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/spreadsheet"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/storage"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
	"github.com/Orfeo42/NoFreeLunch/internal/webui"
)

const (
	serveCommand   = "serve"
	migrateCommand = "migrate"
	openAPICommand = "openapi"
	importCommand  = "import"
	confirmFlag    = "--confirm"
	openAPIVersion = "dev"
	exitFailure    = 1
	exitUsage      = 2
)

type usageError string

func (e usageError) Error() string {
	return string(e)
}

const errUsage usageError = "usage: nofreelunch [serve|migrate|openapi|import [--confirm] < file.xlsx]"

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout)
	stop()
	if err == nil {
		return
	}
	slog.LogAttrs(ctx, slog.LevelError, "command failed", append(apperr.Attrs(err), slog.Any("error", err))...)
	if errors.Is(err, errUsage) {
		os.Exit(exitUsage)
	}
	os.Exit(exitFailure)
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer) error {
	command := serveCommand
	if len(args) > 0 {
		command = args[0]
	}
	confirm := slices.Equal(args, []string{importCommand, confirmFlag})
	switch {
	case len(args) > 1 && !confirm:
		return apperr.Wrap(errUsage, "parse arguments", slog.Any("arguments", args))
	case command == serveCommand:
		return serve(ctx)
	case command == migrateCommand:
		return migrate(ctx)
	case command == importCommand:
		return importSpreadsheet(ctx, confirm, stdin, stdout)
	case command == openAPICommand:
		return writeOpenAPI(stdout)
	default:
		return apperr.Wrap(errUsage, "parse arguments", slog.Any("arguments", args))
	}
}

func writeOpenAPI(stdout io.Writer) error {
	_, spec := httpapi.New(openAPIVersion, registrars(nil, nil)...)
	document, err := spec.YAML()
	if err != nil {
		return apperr.Wrap(err, "encode openapi document")
	}
	if _, err := stdout.Write(document); err != nil {
		return apperr.Wrap(err, "write openapi document")
	}
	return nil
}

func importSpreadsheet(ctx context.Context, confirm bool, stdin io.Reader, stdout io.Writer) error {
	cfg, err := config.LoadPostgres()
	if err != nil {
		return apperr.Wrap(err, "load configuration")
	}
	db, err := postgres.Open(ctx, cfg)
	if err != nil {
		return apperr.Wrap(err, "open database")
	}
	if err := postgres.CheckMigrated(ctx, db); err != nil {
		return apperr.Wrap(errors.Join(err, db.Close()), "check database")
	}
	stocks := stock.NewService(db, settings.NewService(db), time.Now)
	err = spreadsheet.NewService(db, stocks).Import(ctx, stdin, confirm, stdout)
	return errors.Join(err, apperr.Wrap(db.Close(), "close database"))
}

func registrars(db *sqlx.DB, store *storage.Store) []httpapi.Registrar {
	settingsService := settings.NewService(db)
	vatRateService := vatrate.NewService(db)
	paymentTermService := paymentterm.NewService(db)
	customerService := customer.NewService(db)
	stockService := stock.NewService(db, settingsService, time.Now)
	orderService := order.NewService(db)
	companyService := company.NewService(db, store)
	productService := product.NewService(db)
	invoiceService := invoice.NewService(db, customerService, paymentTermService, stockService)
	receiptService := cashreceipt.NewService(db, stockService)
	overviewService := overview.NewService(invoiceService, orderService, stockService, receiptService,
		companyService, customerService, productService)
	return []httpapi.Registrar{
		settingsService.Register,
		companyService.Register,
		customerService.Register,
		vatRateService.Register,
		paymentTermService.Register,
		productService.Register,
		stockService.Register,
		pricing.NewService(vatRateService).Register,
		orderService.Register,
		invoiceService.Register,
		receiptService.Register,
		overviewService.Register,
	}
}

func serve(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return apperr.Wrap(err, "load configuration")
	}
	var ui http.Handler
	if cfg.WebDir != "" {
		ui, err = webui.NewHandler(cfg.WebDir)
		if err != nil {
			return apperr.Wrap(err, "open web interface")
		}
	}
	db, err := postgres.Open(ctx, cfg.Postgres)
	if err != nil {
		return apperr.Wrap(err, "open database")
	}
	if err := postgres.CheckMigrated(ctx, db); err != nil {
		return apperr.Wrap(errors.Join(err, db.Close()), "check database")
	}
	handler, _ := httpapi.New(cfg.Version, registrars(db, storage.New(cfg.S3))...)
	if ui != nil {
		mux := http.NewServeMux()
		mux.Handle("/api/", handler)
		mux.Handle("/", ui)
		handler = httpapi.Recover(mux)
	}
	err = server.Run(ctx,
		server.New(cfg.HTTPPort, handler),
		server.New(cfg.HealthPort, health.NewHandler(db.DB)))
	return errors.Join(err, apperr.Wrap(db.Close(), "close database"))
}

func migrate(ctx context.Context) error {
	cfg, err := config.LoadPostgres()
	if err != nil {
		return apperr.Wrap(err, "load configuration")
	}
	db, err := postgres.WaitOpen(ctx, cfg)
	if err != nil {
		return apperr.Wrap(err, "open database")
	}
	err = postgres.Migrate(ctx, db)
	if err := errors.Join(err, apperr.Wrap(db.Close(), "close database")); err != nil {
		return apperr.Wrap(err, "migrate database")
	}
	slog.LogAttrs(ctx, slog.LevelInfo, "database migrations applied")
	return nil
}
