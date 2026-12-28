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
				return exec(ctx, catalog.NewService(database, catalog.NewRegistry()), args[1:])
			},
		}
	}

	return &ff.Command{
		Name:      "admin",
		Usage:     "magpie admin <SUBCOMMAND> DB_PATH ...",
		ShortHelp: "manage households and shared catalog records locally",
		Flags:     flags,
		Subcommands: []*ff.Command{
			newImportCommand(flags, out),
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
			command("rename-household", " HOUSEHOLD_ID NAME", "rename a household", 2,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					id, err := adminID("household", args[0])
					if err != nil {
						return err
					}
					return svc.RenameHousehold(ctx, id, args[1])
				}),
			command("merge-households", " FROM_ID INTO_ID MERGE", "move everything into another household and delete the first", 3, mergeHouseholds),
			command("collection", " HOUSEHOLD_ID", "list a household's copies and wishlist entries with their IDs", 1,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					return listCollection(ctx, svc, out, args[0])
				}),
			command("transfer-wish", " WISH_ID HOUSEHOLD_ID", "move a wishlist entry to another household", 2, transferWish),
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

func transferWish(ctx context.Context, svc *catalog.Service, args []string) error {
	id, err := adminID("wish", args[0])
	if err != nil {
		return err
	}
	hid, err := adminID("household", args[1])
	if err != nil {
		return err
	}
	return svc.TransferWant(ctx, id, hid)
}

func mergeHouseholds(ctx context.Context, svc *catalog.Service, args []string) error {
	if args[2] != "MERGE" {
		return fmt.Errorf("pass MERGE to confirm moving everything and deleting the first household")
	}
	from, err := adminID("household", args[0])
	if err != nil {
		return err
	}
	to, err := adminID("household", args[1])
	if err != nil {
		return err
	}
	return svc.MergeHouseholds(ctx, from, to)
}

func listCollection(ctx context.Context, svc *catalog.Service, out io.Writer, rawID string) error {
	id, err := adminID("household", rawID)
	if err != nil {
		return err
	}
	if _, err := svc.Household(ctx, id); err != nil {
		return err
	}
	views, err := svc.Search(ctx, catalog.SearchQuery{})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, "TYPE\tID\tTITLE\tFORMAT\tDETAILS"); err != nil {
		return err
	}
	row := func(kind string, id int64, title, format string, details []byte) error {
		_, err := fmt.Fprintf(out, "%s\t%d\t%q\t%q\t%s\n", kind, id, title, format, details)
		return err
	}
	for _, v := range views {
		for _, c := range v.Copies {
			if c.HouseholdID != id {
				continue
			}
			if err := row("copy", c.ID, v.Item.Title, c.Format, c.Details); err != nil {
				return err
			}
		}
		for _, w := range v.Wants {
			if w.HouseholdID != id {
				continue
			}
			if err := row("wish", w.ID, v.Item.Title, w.Format, w.Details); err != nil {
				return err
			}
		}
	}
	return nil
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
