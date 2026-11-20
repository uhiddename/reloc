package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/uhiddename/reloc/internal/auth"
	"golang.org/x/term"
)

func userAdd(ctx context.Context, e env, args []string) error {
	flags := flag.NewFlagSet("user add", flag.ContinueOnError)
	username, email := userFlags(flags)
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if *username == "" || *email == "" {
		flags.Usage()
		return usagef("user add: -username and -email are required")
	}

	password, err := readNewPassword()
	if err != nil {
		return fmt.Errorf("user add: %w", err)
	}
	u, err := e.app.CreateUser(ctx, auth.User{
		Username: *username,
		Email:    *email,
	}, password)
	if err != nil {
		return err
	}
	fmt.Printf("user %d %s\n", u.ID, u.Username)
	return nil
}

// readNewPassword asks for the password twice on the terminal, without
// echo. Without a terminal it reads one line from stdin, for scripts.
// Never a flag: it would stay in the shell history and in ps.
func readNewPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !(errors.Is(err, io.EOF) && line != "") {
			return "", fmt.Errorf("read password: %w", err)
		}
		return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), nil
	}
	first, err := readPassword(fd, "Password: ")
	if err != nil {
		return "", err
	}
	second, err := readPassword(fd, "Repeat password: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("passwords do not match")
	}
	return first, nil
}

func readPassword(fd int, prompt string) (string, error) {
	_, _ = fmt.Fprint(os.Stderr, prompt)
	p, err := term.ReadPassword(fd)
	_, _ = fmt.Fprintln(os.Stderr) // the Enter is not echoed either
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return string(p), nil
}
