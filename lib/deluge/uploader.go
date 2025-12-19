package deluge

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	deluge "github.com/autobrr/go-deluge"
)

// Uploader manages torrent upload operations to a Deluge daemon.
// Handles connection, authentication, and batch torrent file uploads
// using native RPC protocol.
type Uploader struct {
	Host     string
	Port     uint
	Username string
	Password string
	Files    []string
	client   *deluge.ClientV2
}

// Run executes the complete upload workflow: connect, upload all files, disconnect.
// Returns an error if connection fails or if any uploads fail.
// Gracefully handles context cancellation for clean shutdown.
func (u *Uploader) Run(ctx context.Context) error {
	if err := u.connect(ctx); err != nil {
		return fmt.Errorf("failed to connect to Deluge daemon: %w", err)
	}
	defer u.close()

	return u.uploadAll(ctx)
}

// connect establishes a connection to the Deluge daemon and authenticates.
// Uses Deluge v2 protocol which is compatible with Deluge 2.0+.
func (u *Uploader) connect(ctx context.Context) error {
	settings := deluge.Settings{
		Hostname: u.Host,
		Port:     u.Port,
		Login:    u.Username,
		Password: u.Password,
	}

	u.client = deluge.NewV2(settings)

	if err := u.client.Connect(ctx); err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}

	slog.Debug("Connected to Deluge daemon", "host", u.Host, "port", u.Port)
	return nil
}

// close terminates the connection to the Deluge daemon.
// Safe to call multiple times or on nil client.
func (u *Uploader) close() {
	if u.client != nil {
		u.client.Close()
		slog.Debug("Disconnected from Deluge daemon")
	}
}

// uploadAll processes all configured torrent files.
// Logs individual failures but continues processing remaining files.
// Returns an error summarizing any failures, or nil if all uploads succeeded.
func (u *Uploader) uploadAll(ctx context.Context) error {
	var failed []string
	total := len(u.Files)

	for i, file := range u.Files {
		select {
		case <-ctx.Done():
			slog.Info("Context cancelled, stopping uploads")
			return ctx.Err()
		default:
		}

		fileNum := i + 1
		slog.Info("Uploading torrent", "current", fileNum, "total", total, "file", filepath.Base(file))

		if err := u.uploadFile(ctx, file); err != nil {
			if err == ErrAlreadyInSession {
				slog.Info("Torrent already in session, skipping", "file", filepath.Base(file))
				continue
			}
			slog.Error("Failed to upload torrent", "file", file, "error", err)
			failed = append(failed, file)
			continue
		}

		slog.Info("Successfully uploaded torrent", "file", filepath.Base(file))
	}

	if len(failed) > 0 {
		return fmt.Errorf("failed to upload %d of %d torrents", len(failed), total)
	}
	return nil
}

// ErrAlreadyInSession indicates the torrent is already added to Deluge.
var ErrAlreadyInSession = fmt.Errorf("torrent already in session")

// uploadFile reads a .torrent file and uploads it to the Deluge daemon.
// The file is read, base64-encoded, and sent via the AddTorrentFile RPC method.
// Returns ErrAlreadyInSession if the torrent already exists in Deluge.
// Returns an error if file reading or upload fails.
func (u *Uploader) uploadFile(ctx context.Context, filePath string) error {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read torrent file: %w", err)
	}

	encoded := base64.StdEncoding.EncodeToString(content)
	fileName := filepath.Base(filePath)

	hash, err := u.client.AddTorrentFile(ctx, fileName, encoded, nil)
	if err != nil {
		if strings.Contains(err.Error(), "already in session") {
			return ErrAlreadyInSession
		}
		return fmt.Errorf("failed to add torrent: %w", err)
	}

	slog.Debug("Torrent added", "hash", hash, "file", fileName)
	return nil
}
