// Command seed-users creates (or resets) one sign-in per kind of account for
// local development: a free listener, a premium listener, and one admin per
// system role, each with favourites, listening history and a streak.
//
// No password is stored in the repository. Each run generates new random
// passwords (or uses SEED_PASSWORD for every account) and prints them once.
// Running it again resets the same accounts.
//
// Usage, from the repository root:
//
//	make seed-users                 # admins sign in with email + password
//	make seed-users ARGS=-with-2fa  # also enrol an authenticator for admins
//
// or from server/:
//
//	go run ./cmd/seed-users [-with-2fa] [-out FILE]
//
// It reads the same DATABASE_URL, ENV and JWT_SECRET as the API, and refuses
// any ENV other than development or test.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/Teamthy/i-confess/internal/config"
	"github.com/Teamthy/i-confess/internal/db"
	"github.com/Teamthy/i-confess/internal/seed"
)

func main() {
	withMFA := flag.Bool("with-2fa", false, "enrol an authenticator (TOTP) factor for every seeded admin")
	outPath := flag.String("out", "", "also write the credentials to this file (mode 0600); keep it out of git")
	flag.Parse()

	cfg := config.Load()
	if err := seed.RefuseOutsideDev(cfg.Env); err != nil {
		fail(err)
	}

	conn, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		fail(err)
	}
	defer conn.Close()

	ctx := context.Background()
	// The accounts' favourites and history point at the canonical catalogue,
	// so make sure it exists. This is idempotent, and the API does the same at
	// boot in every environment.
	if _, _, err := seed.EnsureContent(ctx, conn); err != nil {
		fail(fmt.Errorf("ensure catalogue: %w", err))
	}

	accounts, err := seed.SeedUsers(ctx, conn, seed.UserSeedOptions{
		Env:      cfg.Env,
		Password: os.Getenv("SEED_PASSWORD"),
		WithMFA:  *withMFA,
		MFAKey:   cfg.JWTSecret,
	})
	if err != nil {
		fail(err)
	}

	if err := printCredentials(os.Stdout, accounts, *withMFA, cfg.AdminMFARequired); err != nil {
		fail(err)
	}
	if *outPath != "" {
		f, err := os.OpenFile(*outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			fail(err)
		}
		if err := printCredentials(f, accounts, *withMFA, cfg.AdminMFARequired); err != nil {
			fail(err)
		}
		if err := f.Close(); err != nil {
			fail(err)
		}
		fmt.Fprintf(os.Stderr, "seed-users: credentials also written to %s\n", *outPath)
	}
}

// printCredentials renders into a buffer and writes once, so a failed write
// (a full disk with -out) is reported instead of leaving a partial file.
func printCredentials(out io.Writer, accounts []seed.SeedAccount, withMFA, mfaRequired bool) error {
	w := &strings.Builder{}
	fmt.Fprintln(w, "I CONFESS seed logins (development only)")
	fmt.Fprintln(w)
	rows := &strings.Builder{}
	fmt.Fprintln(rows, "EMAIL\tPASSWORD\tACCOUNT\tFAVS\tSTREAK")
	for _, a := range accounts {
		kind := a.Plan + " listener"
		if a.Role != "" {
			kind = "admin: " + a.Role
		}
		fmt.Fprintf(rows, "%s\t%s\t%s\t%d\t%dd\n", a.Email, a.Password, kind, a.Favourites, a.StreakDays)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := io.WriteString(tw, rows.String()); err != nil {
		return err
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(w)

	switch {
	case withMFA:
		fmt.Fprintln(w, "Admin 2FA is enrolled. Add each secret to an authenticator app (or open the")
		fmt.Fprintln(w, "otpauth link on a phone), then sign in with email, password and the 6-digit code.")
		fmt.Fprintln(w)
		for _, a := range accounts {
			if a.TOTPSecret == "" {
				continue
			}
			fmt.Fprintf(w, "%s\n  secret:   %s\n  otpauth:  %s\n  recovery: %s\n",
				a.Email, a.TOTPSecret, a.OTPAuthURI, strings.Join(a.RecoveryCodes, "  "))
		}
	case mfaRequired:
		fmt.Fprintln(w, "WARNING: ADMIN_MFA_REQUIRED is on but no factor was enrolled, so admins will be")
		fmt.Fprintln(w, "asked to enrol before the console opens. Re-run with -with-2fa to pre-enrol.")
	default:
		fmt.Fprintln(w, "Admins sign in with email and password only: ADMIN_MFA_REQUIRED is off in")
		fmt.Fprintln(w, "development. Re-run with -with-2fa to test the production 2FA sign-in.")
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Running this again resets every account above to new passwords.")
	_, err := io.WriteString(out, w.String())
	return err
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "seed-users:", err)
	os.Exit(1)
}
