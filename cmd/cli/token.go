// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/urfave/cli/v3"
)

// tokenSecretBytes is the entropy behind one token. 32 bytes is the same width
// as the digests the server compares with, so a token is not the weakest part
// of the check.
const tokenSecretBytes = 32

// tokenNewCmd prints a token and the configuration line it belongs in. It is
// the entry point the rest of the flow refers to: connect needs a secret, and
// the server needs the same secret in CORTEXIQ_API_TOKENS.
func tokenNewCmd(_ context.Context, cmd *cli.Command) error {
	name := strings.TrimSpace(cmd.String("name"))
	if name == "" {
		return errors.New("--name is required: it is what the server logs and what tells one app's writes from another's")
	}
	namespace := strings.TrimSpace(cmd.String("namespace"))
	if namespace != "" {
		return errors.New("--namespace is gone on purpose: a token is per app, and an app works in more than one project. The client is asked for the namespace on every write and finds it with list_namespaces.")
	}
	scope := strings.TrimSpace(cmd.String("scope"))
	switch scope {
	case "", "rw", "ro":
	default:
		return fmt.Errorf("--scope %q: want rw or ro", scope)
	}

	var spaces []string
	for _, v := range cmd.StringSlice("memoryspace") {
		v = strings.TrimSpace(v)
		if _, err := memoryspace.Normalize(v); err != nil {
			return err
		}
		spaces = append(spaces, v)
	}

	secret, err := newTokenSecret()
	if err != nil {
		return err
	}

	entry := auth.Token{Name: name, Secret: secret, Scope: scope}
	if len(spaces) == 1 {
		entry.Memoryspace = spaces[0]
	} else {
		entry.Memoryspaces = spaces
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	fmt.Println("Token (shown once; it is not stored anywhere):")
	fmt.Println()
	fmt.Println("  " + secret)
	fmt.Println()
	fmt.Println("Add this entry to CORTEXIQ_API_TOKENS on the server, then restart it:")
	fmt.Println()
	fmt.Println("  " + string(line))
	fmt.Println()
	fmt.Println("The token carries no namespace. A client works in more than one project, so it is")
	fmt.Println("asked where each memory belongs and answers with list_namespaces.")
	fmt.Println()
	fmt.Println("Point a client at the server with:")
	fmt.Println()
	fmt.Printf("  export CORTEXIQ_API_TOKEN=%s\n", secret)
	fmt.Println("  cortexiq connect --env-ref CORTEXIQ_API_TOKEN --url <your server>/mcp")
	return nil
}

// tokenCreateCmd stores a token in the database: it works at once, without a
// restart.
func tokenCreateCmd(ctx context.Context, cmd *cli.Command) error {
	bc := getBootstrap(cmd)
	// Without a configured token the server asks nobody for one, and a stored
	// token would suggest a protection that is not there.
	if !bc.Auth.Enabled() {
		return errors.New("authentication is off: set CORTEXIQ_API_TOKEN (your own full-access token) and restart, then create more tokens here")
	}
	var spaces []string
	for _, v := range cmd.StringSlice("memoryspace") {
		spaces = append(spaces, strings.TrimSpace(v))
	}
	secret, t, err := auth.NewStore(bc.Pool).Create(ctx, cmd.String("name"), strings.TrimSpace(cmd.String("scope")), spaces)
	if err != nil {
		return err
	}
	fmt.Printf("Token %d (%s) created for %s. It works now.\n\n", t.ID, t.Name, strings.Join(t.Memoryspaces, ", "))
	fmt.Println("Shown once; only its hash is stored:")
	fmt.Println()
	fmt.Println("  " + secret)
	fmt.Println()
	fmt.Println("Point a client at the server with:")
	fmt.Println()
	fmt.Printf("  export CORTEXIQ_API_TOKEN=%s\n", secret)
	fmt.Println("  cortexiq connect --env-ref CORTEXIQ_API_TOKEN --url <your server>/mcp")
	return nil
}

func tokenListCmd(ctx context.Context, cmd *cli.Command) error {
	list, err := auth.NewStore(getBootstrap(cmd).Pool).List(ctx)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		fmt.Println("No tokens in the database. Tokens from CORTEXIQ_API_TOKENS are not listed.")
		return nil
	}
	for _, t := range list {
		state := "active"
		if t.RevokedAt != nil {
			state = "revoked " + t.RevokedAt.Format(time.DateOnly)
		}
		fmt.Printf("%d\t%s\t%s\t%s\tcreated %s\t%s\n", t.ID, t.Name, t.Scope,
			strings.Join(t.Memoryspaces, ","), t.CreatedAt.Format(time.DateOnly), state)
	}
	return nil
}

func tokenRevokeCmd(ctx context.Context, cmd *cli.Command) error {
	id, err := strconv.ParseInt(strings.TrimSpace(cmd.Args().First()), 10, 64)
	if err != nil {
		return errors.New("usage: cortexiq token revoke <id> (see cortexiq token list)")
	}
	if err := auth.NewStore(getBootstrap(cmd).Pool).Revoke(ctx, id); err != nil {
		return err
	}
	fmt.Printf("Token %d revoked.\n", id)
	return nil
}

// newTokenSecret returns a URL-safe secret. The alphabet matters: a token ends
// up in shell commands, JSON and HTTP headers, and base64url survives all three
// without quoting.
func newTokenSecret() (string, error) {
	buf := make([]byte, tokenSecretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
