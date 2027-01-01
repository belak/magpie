package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/peterbourgon/ff/v4"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/kind/other"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/store"
)

func newAdminCommand(rootFlags *ff.FlagSet, out io.Writer) *ff.Command {
	flags := ff.NewFlagSet("admin").SetParent(rootFlags)
	type action func(context.Context, *catalog.Service, []string) error
	// command takes argc arguments after DB_PATH, or that many and up when
	// more is set.
	command := func(name, params, help string, argc int, more bool, exec action) *ff.Command {
		usage := "magpie admin " + name + " DB_PATH" + params
		return &ff.Command{
			Name:      name,
			Usage:     usage,
			ShortHelp: help,
			Flags:     ff.NewFlagSet(name).SetParent(flags),
			Exec: func(ctx context.Context, args []string) error {
				if len(args) < argc+1 || (len(args) > argc+1 && !more) || strings.TrimSpace(args[0]) == "" {
					return fmt.Errorf("usage: %s", usage)
				}
				database, err := store.OpenExisting(ctx, args[0])
				if err != nil {
					return err
				}
				defer database.Close()
				return exec(ctx, catalog.NewService(database, catalog.NewRegistry(movie.New(), tv.New(), music.New(), other.New())), args[1:])
			},
		}
	}

	return &ff.Command{
		Name:      "admin",
		Usage:     "magpie admin <SUBCOMMAND> DB_PATH ...",
		ShortHelp: "manage collections and their members locally",
		Flags:     flags,
		Subcommands: []*ff.Command{
			newImportCommand(flags, out),
			command("users", "", "list everyone who has signed in", 0, false,
				func(ctx context.Context, svc *catalog.Service, _ []string) error {
					return listUsers(ctx, svc, out)
				}),
			command("collections", "", "list collections with their kinds and members", 0, false,
				func(ctx context.Context, svc *catalog.Service, _ []string) error {
					return listCollections(ctx, svc, out)
				}),
			command("create-collection", " NAME KIND", "create a collection of movie, tv, music, or other items", 2, false,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					c, err := svc.CreateCollection(ctx, args[0], args[1])
					if err != nil {
						return err
					}
					_, err = fmt.Fprintf(out, "%d\t%q\n", c.ID, c.Name)
					return err
				}),
			command("rename-collection", " COLLECTION_ID NAME", "rename a collection", 2, false,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					id, err := adminID("collection", args[0])
					if err != nil {
						return err
					}
					return svc.UpdateCollection(ctx, id, args[1], "")
				}),
			command("add-member", " COLLECTION_ID USER_ID", "make a user an editor of a collection", 2, false,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					return changeMember(ctx, args, setRole(svc, catalog.Editor))
				}),
			command("add-viewer", " COLLECTION_ID USER_ID", "make a user a viewer of a collection, who can't change it", 2, false,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					return changeMember(ctx, args, setRole(svc, catalog.Viewer))
				}),
			command("remove-member", " COLLECTION_ID USER_ID", "take a user out of a collection", 2, false,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					return changeMember(ctx, args, svc.RemoveMember)
				}),
			command("collection", " COLLECTION_ID", "list a collection's copies and wishlist entries with their IDs", 1, false,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					return listCollection(ctx, svc, out, args[0])
				}),
			command("move-items", " COLLECTION_ID ITEM_ID...", "move titles to another collection of the same kind", 2, true,
				func(ctx context.Context, svc *catalog.Service, args []string) error {
					return moveItems(ctx, svc, out, args)
				}),
			command("delete-item", " ITEM_ID DELETE", "delete a title and all its copies and wishlist entries", 2, false, deleteItem),
		},
	}
}

func listUsers(ctx context.Context, svc *catalog.Service, out io.Writer) error {
	users, err := svc.Users(ctx)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, "USER_ID\tNAME\tEMAIL\tSUBJECT"); err != nil {
		return err
	}
	for _, u := range users {
		if _, err := fmt.Fprintf(out, "%d\t%q\t%q\t%q\n", u.ID, u.Name, u.Email, u.Subject); err != nil {
			return err
		}
	}
	return nil
}

func listCollections(ctx context.Context, svc *catalog.Service, out io.Writer) error {
	collections, err := svc.Collections(ctx)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, "COLLECTION_ID\tNAME\tKIND\tEDITORS\tVIEWERS"); err != nil {
		return err
	}
	for _, c := range collections {
		members, err := svc.Members(ctx, c.ID)
		if err != nil {
			return err
		}
		ids := map[catalog.Role][]string{}
		for _, m := range members {
			ids[m.Role] = append(ids[m.Role], strconv.FormatInt(m.ID, 10))
		}
		list := func(role catalog.Role) string { return cmp.Or(strings.Join(ids[role], ","), "-") }
		if _, err := fmt.Fprintf(out, "%d\t%q\t%s\t%s\t%s\n", c.ID, c.Name, c.Kind, list(catalog.Editor), list(catalog.Viewer)); err != nil {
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

// setRole is SetMember for one role.
func setRole(svc *catalog.Service, role catalog.Role) func(ctx context.Context, collectionID, userID int64) error {
	return func(ctx context.Context, collectionID, userID int64) error {
		return svc.SetMember(ctx, collectionID, userID, role)
	}
}

// changeMember adds or removes a collection's member.
func changeMember(ctx context.Context, args []string, change func(ctx context.Context, collectionID, userID int64) error) error {
	collectionID, err := adminID("collection", args[0])
	if err != nil {
		return err
	}
	userID, err := adminID("user", args[1])
	if err != nil {
		return err
	}
	return change(ctx, collectionID, userID)
}

func moveItems(ctx context.Context, svc *catalog.Service, out io.Writer, args []string) error {
	collectionID, err := adminID("collection", args[0])
	if err != nil {
		return err
	}
	ids := make([]int64, len(args)-1)
	for i, arg := range args[1:] {
		if ids[i], err = adminID("item", arg); err != nil {
			return err
		}
	}
	if err := svc.MoveItems(ctx, collectionID, ids); err != nil {
		return err
	}
	items := "items"
	if len(ids) == 1 {
		items = "item"
	}
	_, err = fmt.Fprintf(out, "%d %s moved\n", len(ids), items)
	return err
}

// listCollection lists what a collection holds. A title without copies or
// wishes gets a row of its own, since move-items and delete-item need its ID.
func listCollection(ctx context.Context, svc *catalog.Service, out io.Writer, rawID string) error {
	id, err := adminID("collection", rawID)
	if err != nil {
		return err
	}
	if _, err := svc.Collection(ctx, id); err != nil {
		return fmt.Errorf("collection %d: %w", id, err)
	}
	views, err := svc.Search(ctx, catalog.SearchQuery{CollectionID: id})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, "ITEM_ID\tTYPE\tID\tTITLE\tFORMAT\tDETAILS"); err != nil {
		return err
	}
	row := func(item catalog.Item, kind, id, format string, details []byte) error {
		_, err := fmt.Fprintf(out, "%d\t%s\t%s\t%q\t%q\t%s\n", item.ID, kind, id, item.Title, format, details)
		return err
	}
	for _, v := range views {
		if len(v.Copies)+len(v.Wants) == 0 {
			if err := row(v.Item, "item", "-", "", v.Item.Details); err != nil {
				return err
			}
		}
		for _, c := range v.Copies {
			if err := row(v.Item, "copy", strconv.FormatInt(c.ID, 10), c.Format, c.Details); err != nil {
				return err
			}
		}
		for _, w := range v.Wants {
			if err := row(v.Item, "wish", strconv.FormatInt(w.ID, 10), w.Format, w.Details); err != nil {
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
