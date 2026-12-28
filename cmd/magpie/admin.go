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
				database, err := store.OpenExisting(ctx, args[0])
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
		ShortHelp: "manage households and shared catalog records locally",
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
					uid, err := adminID("user", args[0])
					if err != nil {
						return err
					}
					hid, err := adminID("household", args[1])
					if err != nil {
						return err
					}
					return svc.SetUserHousehold(ctx, uid, hid)
				}),
			command("transfer-copy", " COPY_ID HOUSEHOLD_ID", "move a copy to another household", 2, transferCopy),
			command("delete-item", " ITEM_ID DELETE", "delete a shared title and all its copies and wishlist entries", 2, deleteItem),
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

func adminID(kind, raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid %s ID %q", kind, raw)
	}
	return id, nil
}

func transferCopy(ctx context.Context, svc *catalog.Service, args []string) error {
	id, err := adminID("copy", args[0])
	if err != nil {
		return err
	}
	hid, err := adminID("household", args[1])
	if err != nil {
		return err
	}
	return svc.TransferCopy(ctx, id, hid)
}

func deleteItem(ctx context.Context, svc *catalog.Service, args []string) error {
	if args[1] != "DELETE" {
		return fmt.Errorf("pass DELETE to confirm deleting the title and all its copies and wishlist entries")
	}
	id, err := adminID("item", args[0])
	if err != nil {
		return err
	}
	return svc.DeleteItem(ctx, id)
}
