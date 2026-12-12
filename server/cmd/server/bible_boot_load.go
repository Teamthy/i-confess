package main

// One-shot Bible load at startup, for hosts that cannot run a separate job.
//
// The importer stays a separate binary (cmd/bible-import, shipped next to the
// server in the Docker image) and keeps every guarantee it has: registry
// checksums, verification before any write, one transaction per translation,
// idempotent re-runs. This file only lets the API process start it when the
// operator sets BIBLE_LOAD_ON_BOOT, because the free Render plan this project
// uses offers no shell, one-off jobs or free cron jobs (see docs/RENDER.md).
//
//	BIBLE_LOAD_ON_BOOT=all            every registry translation
//	BIBLE_LOAD_ON_BOOT=kjv,yoruba     only these
//
// Translations that already hold verses are skipped, so a restart costs one
// query. Each translation runs as its own fetch/verify/load so one changed
// upstream file does not block the other nineteen, and the server keeps
// serving while it runs. Remove the variable once the log says it is done.

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/bible"
	"github.com/Teamthy/i-confess/internal/db"
)

// bibleBootSelection turns BIBLE_LOAD_ON_BOOT into registry versions.
func bibleBootSelection(raw string) ([]bible.Version, error) {
	raw = strings.TrimSpace(raw)
	switch strings.ToLower(raw) {
	case "", "0", "false", "off", "no":
		return nil, nil
	case "all", "1", "true", "on", "yes":
		return bible.Versions, nil
	}
	out := make([]bible.Version, 0, 4)
	for _, id := range strings.Split(raw, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		v, ok := bible.VersionByID(id)
		if !ok {
			return nil, fmt.Errorf("unknown translation %q", id)
		}
		out = append(out, v)
	}
	return out, nil
}

// startBibleBootLoad runs the importer in the background when asked to.
func startBibleBootLoad(ctx context.Context, conn *db.DB, dsn string) {
	versions, err := bibleBootSelection(os.Getenv("BIBLE_LOAD_ON_BOOT"))
	if err != nil {
		log.Printf("bible-boot-load: BIBLE_LOAD_ON_BOOT: %v; nothing loaded", err)
		return
	}
	if len(versions) == 0 {
		return
	}
	importer, err := importerPath()
	if err != nil {
		log.Printf("bible-boot-load: %v; nothing loaded", err)
		return
	}
	go runBibleBootLoad(ctx, conn, dsn, importer, versions)
}

func importerPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("BIBLE_IMPORTER")); p != "" {
		return p, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	p := filepath.Join(filepath.Dir(self), "iconfess-bible-import")
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("importer binary not found at %s", p)
	}
	return p, nil
}

func runBibleBootLoad(ctx context.Context, conn *db.DB, dsn, importer string, versions []bible.Version) {
	loaded := map[string]bool{}
	rows, err := conn.QueryContext(ctx, `SELECT v.id FROM bible_versions v
		WHERE EXISTS (SELECT 1 FROM bible_verses b WHERE b.version_id = v.id)`)
	if err != nil {
		log.Printf("bible-boot-load: cannot read loaded translations: %v; nothing loaded", err)
		return
	}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			loaded[id] = true
		}
	}
	_ = rows.Close()

	todo := make([]bible.Version, 0, len(versions))
	for _, v := range versions {
		if !loaded[v.ID] {
			todo = append(todo, v)
		}
	}
	if len(todo) == 0 {
		log.Printf("bible-boot-load: all %d selected translations already loaded; remove BIBLE_LOAD_ON_BOOT", len(versions))
		return
	}

	// A free Render web service sleeps after 15 minutes without inbound
	// requests, which would kill the import halfway. Requests to our own
	// public URL go through Render's edge and count as traffic.
	stopPing := keepAwake(ctx, os.Getenv("RENDER_EXTERNAL_URL"))
	defer stopPing()

	sources, err := os.MkdirTemp("", "iconfess-bible-")
	if err != nil {
		log.Printf("bible-boot-load: %v; nothing loaded", err)
		return
	}
	defer func() { _ = os.RemoveAll(sources) }()

	log.Printf("bible-boot-load: loading %d translation(s), %d already loaded", len(todo), len(versions)-len(todo))
	var ok, failed []string
	for _, v := range todo {
		if ctx.Err() != nil {
			break
		}
		if err := importOne(ctx, importer, dsn, sources, v.ID); err != nil {
			log.Printf("bible-boot-load: %s FAILED: %v", v.ID, err)
			failed = append(failed, v.ID)
		} else {
			log.Printf("bible-boot-load: %s loaded", v.ID)
			ok = append(ok, v.ID)
		}
		// Keep the disk small: one source file at a time.
		entries, _ := os.ReadDir(sources)
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(sources, e.Name()))
		}
	}
	log.Printf("bible-boot-load: done; loaded=%v failed=%v. Remove BIBLE_LOAD_ON_BOOT once nothing failed.", ok, failed)
}

func importOne(ctx context.Context, importer, dsn, sources, id string) error {
	for _, step := range []string{"fetch", "verify", "load"} {
		stepCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		cmd := exec.CommandContext(stepCtx, importer, step, "-sources", sources, "-only", id)
		cmd.Env = append(os.Environ(), "DATABASE_URL="+dsn)
		out, err := cmd.CombinedOutput()
		cancel()
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if line != "" {
				log.Printf("bible-boot-load: %s %s: %s", id, step, line)
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", step, err)
		}
	}
	return nil
}

func keepAwake(ctx context.Context, base string) func() {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return func() {}
	}
	pingCtx, cancel := context.WithCancel(ctx)
	go func() {
		client := &http.Client{Timeout: 20 * time.Second}
		t := time.NewTicker(4 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-pingCtx.Done():
				return
			case <-t.C:
				req, err := http.NewRequestWithContext(pingCtx, http.MethodGet, base+"/health/live", nil)
				if err != nil {
					return
				}
				if resp, err := client.Do(req); err == nil {
					_ = resp.Body.Close()
				}
			}
		}
	}()
	return cancel
}
