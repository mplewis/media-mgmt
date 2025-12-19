package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"media-mgmt/lib/deluge"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

// delugeUploadCmd represents the deluge-upload command for uploading torrent files
// to a Deluge daemon via native RPC.
var delugeUploadCmd = &cobra.Command{
	Use:   "deluge-upload [torrent files...]",
	Short: "Upload torrent files to a Deluge daemon",
	Long: `Upload one or more .torrent files to a Deluge daemon using native RPC.

Connects to the Deluge daemon, uploads all specified torrent files,
and reports success or failure for each file.

Configuration can be provided via CLI flags, environment variables, or .env file.
Priority (highest to lowest): CLI flags > environment variables > .env file.

Environment variables:
  DELUGE_HOST     - Deluge daemon hostname (default: localhost)
  DELUGE_PORT     - Deluge daemon RPC port (default: 58846)
  DELUGE_USERNAME - Deluge daemon username (default: localclient)
  DELUGE_PASSWORD - Deluge daemon password (required)`,
	Args:         cobra.MinimumNArgs(1),
	SilenceUsage: true,
	RunE:         runDelugeUpload,
}

var (
	delugeHost     string
	delugePort     uint
	delugeUsername string
	delugePassword string
	delugeVerbose  bool
)

func init() {
	delugeUploadCmd.Flags().StringVar(&delugeHost, "host", "", "Deluge daemon hostname (default: localhost, env: DELUGE_HOST)")
	delugeUploadCmd.Flags().UintVar(&delugePort, "port", 0, "Deluge daemon RPC port (default: 58846, env: DELUGE_PORT)")
	delugeUploadCmd.Flags().StringVar(&delugeUsername, "username", "", "Deluge daemon username (default: localclient, env: DELUGE_USERNAME)")
	delugeUploadCmd.Flags().StringVar(&delugePassword, "password", "", "Deluge daemon password (env: DELUGE_PASSWORD)")
	delugeUploadCmd.Flags().BoolVarP(&delugeVerbose, "verbose", "v", false, "Enable verbose logging")
}

// delugeConfig holds resolved configuration for Deluge connection.
type delugeConfig struct {
	Host     string
	Port     uint
	Username string
	Password string
}

// runDelugeUpload executes the torrent upload workflow.
// Loads .env file, resolves configuration from flags and environment,
// connects to Deluge, and uploads all specified torrent files.
func runDelugeUpload(cmd *cobra.Command, args []string) error {
	setupLogging(delugeVerbose)

	_ = godotenv.Load()

	config := resolveDelugeConfig()
	if config.Password == "" {
		return fmt.Errorf("password is required: set --password, DELUGE_PASSWORD env var, or add to .env file")
	}

	slog.Info("Starting Deluge upload",
		"host", config.Host,
		"port", config.Port,
		"files_count", len(args))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		slog.Info("Received signal, shutting down gracefully", "signal", sig)
		cancel()
	}()

	uploader := &deluge.Uploader{
		Host:     config.Host,
		Port:     config.Port,
		Username: config.Username,
		Password: config.Password,
		Files:    args,
	}

	if err := uploader.Run(ctx); err != nil {
		if ctx.Err() == context.Canceled {
			slog.Info("Upload was cancelled by user")
			return nil
		}
		return fmt.Errorf("upload failed: %w", err)
	}

	slog.Info("Upload completed successfully")
	return nil
}

// resolveDelugeConfig merges CLI flags with environment variables.
// CLI flags take precedence over environment variables.
// Environment variables are loaded from .env file if present.
// Returns configuration with defaults applied where applicable.
func resolveDelugeConfig() delugeConfig {
	config := delugeConfig{
		Host:     "localhost",
		Port:     58846,
		Username: "localclient",
	}

	if envHost := os.Getenv("DELUGE_HOST"); envHost != "" {
		config.Host = envHost
	}
	if delugeHost != "" {
		config.Host = delugeHost
	}

	if envPort := os.Getenv("DELUGE_PORT"); envPort != "" {
		var port uint
		fmt.Sscanf(envPort, "%d", &port)
		if port > 0 {
			config.Port = port
		}
	}
	if delugePort != 0 {
		config.Port = delugePort
	}

	if envUsername := os.Getenv("DELUGE_USERNAME"); envUsername != "" {
		config.Username = envUsername
	}
	if delugeUsername != "" {
		config.Username = delugeUsername
	}

	if envPassword := os.Getenv("DELUGE_PASSWORD"); envPassword != "" {
		config.Password = envPassword
	}
	if delugePassword != "" {
		config.Password = delugePassword
	}

	return config
}
