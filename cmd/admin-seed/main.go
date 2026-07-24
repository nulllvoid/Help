// Command admin-seed creates an admin dashboard account. Admin accounts are
// invite-only by design — there is no public signup endpoint — so this CLI
// is how the first (and any subsequent) admin gets created.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/nulllvoid/help/internal/auth"
	"github.com/nulllvoid/help/internal/config"
	"github.com/nulllvoid/help/internal/store"
)

func main() {
	username := flag.String("username", "", "admin username (required)")
	flag.Parse()

	if strings.TrimSpace(*username) == "" {
		fmt.Fprintln(os.Stderr, "usage: admin-seed -username=<name>  (password is prompted)")
		os.Exit(1)
	}

	password, err := readPassword()
	if err != nil {
		log.Fatalf("read password: %v", err)
	}
	if len(password) < 12 {
		log.Fatal("password must be at least 12 characters")
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	db, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}

	admin, err := db.CreateAdmin(ctx, *username, hash)
	if err != nil {
		log.Fatalf("create admin: %v", err)
	}

	fmt.Printf("created admin %q (id=%s)\n", admin.Username, admin.ID)
}

func readPassword() (string, error) {
	fmt.Fprint(os.Stderr, "Password: ")
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(b), err
	}
	// Fall back to plain stdin read for non-interactive/piped input.
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	return strings.TrimRight(line, "\r\n"), err
}
