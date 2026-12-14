package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/account"
	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/mailer"
	"github.com/Bojanni050/cortexiq/internal/webui"
	"github.com/urfave/cli/v3"
)

// dashboardLogin is the sign-in by e-mail link, or nil when it is not fully
// configured.
func dashboardLogin(bc *bootstrap.Context) *webui.Login {
	c := bc.Config
	if c == nil || bc.Pool == nil || c.SMTPHost == "" {
		return nil
	}
	if c.SMTPPassword == "" || c.SMTPFrom == "" || c.PublicURL == "" {
		log.Println("WARNING: sign-in by e-mail is off: set CORTEXIQ_SMTP_PASSWORD, CORTEXIQ_SMTP_FROM and CORTEXIQ_PUBLIC_URL")
		return nil
	}
	if !bc.Auth.Enabled() {
		log.Println("WARNING: sign-in by e-mail is off: it needs authentication, so set CORTEXIQ_API_TOKEN")
		return nil
	}
	login, err := webui.NewLogin(account.NewStore(bc.Pool), newMailer(mailer.SMTP{
		Host:     c.SMTPHost,
		Port:     c.SMTPPort,
		Username: cmp.Or(c.SMTPUsername, c.SMTPFrom),
		Password: c.SMTPPassword,
		From:     c.SMTPFrom,
	}), c.PublicURL)
	if err != nil {
		log.Printf("WARNING: sign-in by e-mail is off: CORTEXIQ_PUBLIC_URL: %v", err)
		return nil
	}
	login.SignupOpen = c.SignupOpen
	login.Forget = bc.ForgetMemoryspace
	login.Brain = func(ctx context.Context, name string) (*brain.Brain, error) {
		space, err := bc.ForMemoryspace(ctx, name)
		if err != nil {
			return nil, err
		}
		return space.Brain, nil
	}
	login.Provision = func(ctx context.Context, name string) error {
		_, err := bc.ForMemoryspace(ctx, name)
		return err
	}
	return login
}

func accountCreateCmd(ctx context.Context, cmd *cli.Command) error {
	email := strings.TrimSpace(cmd.Args().First())
	if email == "" {
		return errors.New("usage: cortexiq account create <e-mail>")
	}
	bc := getBootstrap(cmd)
	a, err := account.NewStore(bc.Pool).Create(ctx, email)
	if err != nil {
		return err
	}
	// Set the schema up now, so a problem shows here and not at the first sign-in.
	if _, err := bc.ForMemoryspace(ctx, a.Memoryspace); err != nil {
		return err
	}
	fmt.Printf("Account for %s created, with memoryspace %s.\n", a.Email, a.Memoryspace)
	if dashboardLogin(bc) == nil {
		fmt.Println("Sign-in by e-mail is not configured yet, so they cannot sign in: see CORTEXIQ_SMTP_HOST.")
		return nil
	}
	fmt.Printf("They sign in at %s/ui/login\n", strings.TrimRight(bc.Config.PublicURL, "/"))
	return nil
}

func accountListCmd(ctx context.Context, cmd *cli.Command) error {
	list, err := account.NewStore(getBootstrap(cmd).Pool).List(ctx)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		fmt.Println("No accounts.")
		return nil
	}
	for _, a := range list {
		state := "active"
		if a.DisabledAt != nil {
			state = "disabled " + a.DisabledAt.Format(time.DateOnly)
		}
		if a.Unlimited {
			state += ", unlimited"
		}
		if a.Admin {
			state += ", admin"
		}
		fmt.Printf("%d\t%s\t%s\tcreated %s\t%s\n", a.ID, a.Email, a.Memoryspace, a.CreatedAt.Format(time.DateOnly), state)
	}
	return nil
}

func accountUnlimitedCmd(ctx context.Context, cmd *cli.Command) error {
	email := strings.TrimSpace(cmd.Args().First())
	if email == "" {
		return errors.New("usage: cortexiq account unlimited [--off] <e-mail>")
	}
	off := cmd.Bool("off")
	if err := account.NewStore(getBootstrap(cmd).Pool).SetUnlimited(ctx, email, !off); err != nil {
		return err
	}
	if off {
		fmt.Println("The limits apply to this account again.")
	} else {
		fmt.Println("This account has no limits any more.")
	}
	return nil
}

func accountAdminCmd(ctx context.Context, cmd *cli.Command) error {
	email := strings.TrimSpace(cmd.Args().First())
	if email == "" {
		return errors.New("usage: cortexiq account admin [--off] <e-mail>")
	}
	off := cmd.Bool("off")
	if err := account.NewStore(getBootstrap(cmd).Pool).SetAdmin(ctx, email, !off); err != nil {
		return err
	}
	if off {
		fmt.Println("This account no longer reaches the default memoryspace.")
	} else {
		fmt.Println("This account now reaches the default memoryspace.")
	}
	return nil
}

func accountDisableCmd(ctx context.Context, cmd *cli.Command) error {
	email := strings.TrimSpace(cmd.Args().First())
	if email == "" {
		return errors.New("usage: cortexiq account disable <e-mail>")
	}
	if err := account.NewStore(getBootstrap(cmd).Pool).Disable(ctx, email); err != nil {
		return err
	}
	fmt.Println("Account disabled and signed out. Its memories are kept.")
	return nil
}

func accountDeleteCmd(ctx context.Context, cmd *cli.Command) error {
	email := strings.TrimSpace(cmd.Args().First())
	if email == "" || !cmd.Bool("yes") {
		return errors.New("usage: cortexiq account delete --yes <e-mail>\nThis removes the account and all its memories for good")
	}
	gone, err := account.NewStore(getBootstrap(cmd).Pool).Delete(ctx, email)
	if err != nil {
		return err
	}
	fmt.Printf("Account deleted, with %d memoryspace(s): %s\n", len(gone), strings.Join(gone, ", "))
	fmt.Println("Backups made earlier still hold its memories until they are removed.")
	return nil
}

// newMailer is replaced in tests, which have no mail server.
var newMailer = func(s mailer.SMTP) webui.Mailer { return s }
