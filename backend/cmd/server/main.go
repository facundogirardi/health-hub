// Comando server: API de health-hub y servidor del frontend.
//
// Variables de entorno:
//
//	PORT                 puerto HTTP (8080)
//	STORAGE              local (por defecto) o gcp
//	DATA_DIR             local: carpeta para la base y los archivos (./data)
//	GCP_PROJECT          gcp: proyecto de Firestore
//	FIRESTORE_DATABASE   gcp: base de Firestore ((default))
//	GCS_BUCKET           gcp: bucket privado para los documentos
//	ADMIN_USERNAME       crea el primer administrador si no hay usuarios
//	ADMIN_PASSWORD       contraseña de ese administrador (en GCP, desde Secret Manager)
//	METRICS_TOKEN        token opcional para /metrics (Prometheus)
//	STATIC_DIR           frontend compilado (./static en el contenedor)
//	SECURE_COOKIES       true detrás de HTTPS (por defecto true si STORAGE=gcp)
//	MAX_UPLOAD_MB        tamaño máximo por documento (20)
//	MAX_STORAGE_MB       espacio total para documentos (4500, dentro de los 5 GB gratis de GCS)
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/facundogirardi/health-hub/internal/api"
	"github.com/facundogirardi/health-hub/internal/blob"
	"github.com/facundogirardi/health-hub/internal/store"
)

var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fin", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx := context.Background()
	var st store.Store
	var bl blob.Store
	secureDefault := false
	switch env("STORAGE", "local") {
	case "gcp":
		project := os.Getenv("GCP_PROJECT")
		bucket := os.Getenv("GCS_BUCKET")
		if project == "" || bucket == "" {
			return errors.New("STORAGE=gcp requiere GCP_PROJECT y GCS_BUCKET")
		}
		fs, err := store.NewFirestore(ctx, project, os.Getenv("FIRESTORE_DATABASE"))
		if err != nil {
			return err
		}
		defer func() { _ = fs.Close() }()
		g, err := blob.NewGCS(ctx, bucket)
		if err != nil {
			return err
		}
		defer func() { _ = g.Close() }()
		st, bl, secureDefault = fs, g, true
	case "local":
		dir := env("DATA_DIR", "data")
		m, err := store.NewMemory(filepath.Join(dir, "health-hub.db"))
		if err != nil {
			return err
		}
		st, bl = m, blob.Local{Dir: filepath.Join(dir, "files")}
		log.Info("almacenamiento local", "dir", dir)
	default:
		return errors.New("STORAGE debe ser local o gcp")
	}

	demo := envBool("DEMO", false)
	srv := api.New(api.Config{
		StaticDir:     os.Getenv("STATIC_DIR"),
		SecureCookies: envBool("SECURE_COOKIES", secureDefault),
		MaxUploadMB:   envInt("MAX_UPLOAD_MB", 20),
		MaxStorageMB:  envInt("MAX_STORAGE_MB", 4500),
		MetricsToken:  os.Getenv("METRICS_TOKEN"),
		Version:       version,
		Demo:          demo,
	}, st, bl, log)
	if demo {
		if err := srv.SeedDemo(ctx); err != nil {
			return err
		}
	} else if err := srv.Bootstrap(ctx, os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_PASSWORD")); err != nil {
		return err
	}

	addr := ":" + env("PORT", "8080")
	hs := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 2 * time.Minute}
	sig, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-sig.Done()
		sh, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = hs.Shutdown(sh)
	}()
	log.Info("escuchando", "addr", addr, "version", version)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envBool(k string, def bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func envInt(k string, def int64) int64 {
	if v, err := strconv.ParseInt(os.Getenv(k), 10, 64); err == nil && v > 0 {
		return v
	}
	return def
}
