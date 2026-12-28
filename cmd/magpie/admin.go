package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/peterbourgon/ff/v4"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/store"
)

func newAdminCommand(rootFlags *ff.FlagSet, out io.Writer) *ff.Command {
	flags := ff.NewFlagSet("admin").SetParent(rootFlags)
	type action func(context.Context, *catalog.Service, []string) error
	command := func(name, params, help string, argc int, exec action) *ff.Command {
		usage := "magpie admin " + name + " DB_PATH" + params
		return &ff.Command{
			Name:      name,
			Usage:     usage,
			ShortHelp: help,
			Flags:     ff.NewFlagSet(name).SetParent(flags),
			Exec: func(ctx context.Context, args []string) error {
				if len(args) != argc+1 || strings.TrimSpace(args[0]) == "" {
					return fmt.Errorf("usage: %s", usage)
				}
				database, err := store.Open(ctx, args[0])
				if err != nil {
					return err
				}
				defer database.Close()
				return exec(ctx, catalog.NewService(database, nil), args[1:])
			},
		}
	}

	return &ff.Command{
		Name:      "admin",
		Usage:     "magpie admin <SUBCOMMAND> DB_PATH ...",
		ShortHelp: "manage local household membership",
		Flags:     flags,
		Subcommands: []*ff.Command{
			command("users", "", "list local users and their assignments", 0,
				func(ctx context.Context, svc *catalog.Service, _ []string) error {
					return listUsers(ctx, svc, out)
				}),
			command("households", "", "list households", 0,
				func(ctx context.Context, svc *catalog.Service, _ []string) error {
					houses, err := svc.Households(ctx)
					if err != nil {
						return err
					}
					for _, h := range houses {
						if _, err := fmt.Fprintf(out, "%d\t%q\n", h.ID, h.Name); err != nil {
							return err
						}
					}
					return nil
				}),
			command("create-household", " NAME", "create a household", 1,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					h, err := svc.CreateHousehold(ctx, args[0])
					if err != nil {
						return err
					}
					_, err = fmt.Fprintf(out, "%d\t%q\n", h.ID, h.Name)
					return err
				}),
			command("assign", " USER_ID HOUSEHOLD_ID", "assign or reassign a local user", 2,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					return assignUser(ctx, svc, args[0], args[1])
				}),
		},
	}
}

func listUsers(ctx context.Context, svc *catalog.Service, out io.Writer) error {
	users, err := svc.Users(ctx)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, "USER_ID\tHOUSEHOLD_ID\tNAME\tEMAIL\tSUBJECT"); err != nil {
		return err
	}
	for _, u := range users {
		assignment := "pending"
		if u.HouseholdID != nil {
			assignment = strconv.FormatInt(*u.HouseholdID, 10)
		}
		_, err := fmt.Fprintf(out, "%d\t%s\t%q\t%q\t%q\n",
			u.ID, assignment, u.Name, u.Email, u.Subject)
		if err != nil {
			return err
		}
	}
	return nil
}

func assignUser(ctx context.Context, svc *catalog.Service, user, household string) error {
	uid, err := strconv.ParseInt(user, 10, 64)
	if err != nil || uid <= 0 {
		return fmt.Errorf("invalid user ID %q", user)
	}
	hid, err := strconv.ParseInt(household, 10, 64)
	if err != nil || hid <= 0 {
		return fmt.Errorf("invalid household ID %q", household)
	}
	return svc.SetUserHousehold(ctx, uid, hid)
}
