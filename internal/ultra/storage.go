package ultra

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/mattn/go-sqlite3"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
)

// The protocol engine uses SQLite-specific SQL. Its working copy is private
// tmpfs, never an independent persistent account database. A consistent image
// lives beside clients and vpn_access in the panel's configured SQL backend.
func RuntimeState(action string) error {
	var db *sql.DB
	var err error
	if config.GetDBKind() == "postgres" {
		db, err = sql.Open("pgx", config.GetDBDSN())
	} else {
		db, err = sql.Open("sqlite3", config.GetDBPath()+"?mode=rw&_busy_timeout=10000")
	}
	if err != nil {
		return err
	}
	defer db.Close()
	return transfer(db, action, "/run/vpn-ultra", "/var/lib/vpn-ultra/vpn-ui.db")
}

func image(ctx context.Context, src, dst string) error {
	db, err := sql.Open("sqlite3", src+"?mode=rw&_busy_timeout=8000")
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, "VACUUM INTO ?", dst)
	return err
}

func transfer(db *sql.DB, action, dir, old string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	runtime := filepath.Join(dir, "vpn-ui.db")
	marker := filepath.Join(dir, "generation")
	if action == "load" {
		if _, err := db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS vpn_runtime (id INTEGER PRIMARY KEY, version TEXT NOT NULL, payload BYTEA NOT NULL)"); err != nil {
			return err
		}
		var data []byte
		var gen string
		err := db.QueryRowContext(ctx, "SELECT version,payload FROM vpn_runtime WHERE id=1").Scan(&gen, &data)
		if errors.Is(err, sql.ErrNoRows) {
			gen = "new"
			if _, err := os.Stat(old); err == nil {
				if err = image(ctx, old, runtime); err != nil {
					return err
				}
			} else if !os.IsNotExist(err) {
				return err
			}
		} else if err != nil {
			return err
		} else {
			if fmt.Sprintf("%x", sha256.Sum256(data)) != gen {
				return errors.New("invalid VPN runtime snapshot")
			}
			if err := os.WriteFile(runtime, data, 0o600); err != nil {
				return err
			}
		}
		return os.WriteFile(marker, []byte(gen), 0o600)
	}
	if action != "save" {
		return errors.New("expected load or save")
	}
	version, err := os.ReadFile(marker)
	if err != nil {
		return err
	}
	temp, err := os.MkdirTemp(dir, "image-")
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	dst := filepath.Join(temp, "copy")
	defer os.Remove(dst)
	if err = image(ctx, runtime, dst); err != nil {
		return err
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		return err
	}
	gen := fmt.Sprintf("%x", sha256.Sum256(data))
	if gen == string(version) {
		return nil
	}
	// Compare-and-swap prevents a pre-restore worker from overwriting a
	// restored database. Use the same parameter order for SQLite and pgx.
	var result sql.Result
	if string(version) == "new" {
		result, err = db.ExecContext(ctx, "INSERT INTO vpn_runtime(id,version,payload) VALUES(1,$1,$2) ON CONFLICT(id) DO NOTHING", gen, data)
	} else {
		result, err = db.ExecContext(ctx, "UPDATE vpn_runtime SET version=$1,payload=$2 WHERE id=1 AND version=$3", gen, data, string(version))
	}
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.New("runtime generation changed, restart vpn-ultra")
	}
	return os.WriteFile(marker, []byte(gen), 0o600)
}
