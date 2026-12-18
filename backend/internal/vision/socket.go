package vision

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"barbershop/internal/platform/database"
)

func Start(db *database.DB, config Config) (func(), error) {
	if config.BusinessID == 0 {
		return func() {}, nil
	}
	dir := filepath.Dir(config.SocketPath)
	if !filepath.IsAbs(config.SocketPath) {
		return nil, errors.New("vision socket requires an absolute path")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, errors.New("vision socket directory must have mode 0700")
	}
	listener, err := net.Listen("unix", config.SocketPath)
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(config.SocketPath, 0600); err != nil {
		listener.Close()
		return nil, err
	}
	server := internalServer(handler{db, config})
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, net.ErrClosed) {
			if !errors.Is(err, http.ErrServerClosed) {
				slog.Error("vision socket stopped")
			}
		}
	}()
	return func() { server.Close() }, nil
}
