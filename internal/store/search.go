package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/belak/magpie/internal/store/db"
)

// SearchFilter narrows SearchItemIDs. Zero values mean "no filter".
//
// Show picks what about the household (any household when HouseholdID is
// 0) an item must have: "" a copy, ShowWishlist a wishlist entry,
// ShowUnripped a copy that isn't ripped, ShowUnowned no copy, ShowUpgrade
// a copy in a format worth upgrading with no copy in a better one (for TV,
// of the same season). Digital, Other, and no format aren't better. With no household and no Show, every item matches.
//
// Upgrades lists each kind's formats worth upgrading, for ShowUpgrade.
type SearchFilter struct {
	Text        string
	Kind        string
	HouseholdID int64
	Show        string
	Upgrades    map[string][]string
	Limit       int
}

// Values for SearchFilter.Show.
const (
	ShowWishlist = "wishlist"
	ShowUnripped = "unripped"
	ShowUnowned  = "unowned"
	ShowUpgrade  = "upgrade"
)

// MatchExpr turns free text into an FTS5 query that prefix-matches every
// word. Only letters, digits, and combining marks survive, so user input
// can never produce FTS5 syntax. The tokenizer strips accents itself.
func MatchExpr(input string) string {
	words := strings.FieldsFunc(strings.ToLower(input), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	for i, w := range words {
		words[i] = `"` + w + `"*`
	}
	return strings.Join(words, " AND ")
}

// IndexItem replaces the search text for an item.
func IndexItem(ctx context.Context, q db.DBTX, itemID int64, text string) error {
	if err := UnindexItem(ctx, q, itemID); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx,
		"INSERT INTO items_fts (rowid, text) VALUES (?, ?)", itemID, text); err != nil {
		return fmt.Errorf("index item: %w", err)
	}
	return nil
}

// UnindexItem removes an item's search text.
func UnindexItem(ctx context.Context, q db.DBTX, itemID int64) error {
	if _, err := q.ExecContext(ctx,
		"DELETE FROM items_fts WHERE rowid = ?", itemID); err != nil {
		return fmt.Errorf("unindex item: %w", err)
	}
	return nil
}

// searchFilters takes kind (?1), household (?2), show (?4), and the
// formats worth upgrading as a JSON object of kind to formats (?5). A
// copy's ripped flag and season are in its details JSON; a missing ripped
// flag counts as not ripped, and copies without seasons compare as equal.
const searchFilters = `
  (?1 = '' OR items.kind = ?1)
  AND CASE ?4
    WHEN 'wishlist' THEN EXISTS (
      SELECT 1 FROM wants w
      WHERE w.item_id = items.id AND (?2 = 0 OR w.household_id = ?2))
    WHEN 'unripped' THEN EXISTS (
      SELECT 1 FROM copies c
      WHERE c.item_id = items.id AND (?2 = 0 OR c.household_id = ?2)
        AND coalesce(json_extract(c.details, '$.ripped'), 0) = 0)
    WHEN 'unowned' THEN NOT EXISTS (
      SELECT 1 FROM copies c
      WHERE c.item_id = items.id AND (?2 = 0 OR c.household_id = ?2))
    WHEN 'upgrade' THEN EXISTS (
      SELECT 1 FROM copies c
      WHERE c.item_id = items.id AND (?2 = 0 OR c.household_id = ?2)
        AND c.format IN (SELECT value FROM json_each(?5, '$.' || items.kind))
        AND NOT EXISTS (
          SELECT 1 FROM copies better
          WHERE better.item_id = items.id AND better.household_id = c.household_id
            AND json_extract(better.details, '$.season') IS json_extract(c.details, '$.season')
            AND coalesce(better.format, '') NOT IN ('', 'Other', 'Digital')
            AND better.format NOT IN (SELECT value FROM json_each(?5, '$.' || items.kind))))
    ELSE ?2 = 0 OR EXISTS (
      SELECT 1 FROM copies c
      WHERE c.item_id = items.id AND c.household_id = ?2)
  END`

// SearchItemIDs returns matching item IDs, best match first when there is
// search text and by sort title otherwise.
func SearchItemIDs(ctx context.Context, q db.DBTX, f SearchFilter) ([]int64, error) {
	upgrades, err := json.Marshal(f.Upgrades)
	if err != nil {
		return nil, fmt.Errorf("encode upgrades: %w", err)
	}
	var (
		query string
		args  = []any{f.Kind, f.HouseholdID, f.Limit, f.Show, string(upgrades)}
	)
	if match := MatchExpr(f.Text); match == "" {
		query = `SELECT items.id FROM items WHERE ` + searchFilters + `
			ORDER BY items.sort_title COLLATE NOCASE, items.id LIMIT ?3`
	} else {
		query = `SELECT items.id FROM items_fts
			JOIN items ON items.id = items_fts.rowid
			WHERE items_fts MATCH ?6 AND ` + searchFilters + `
			ORDER BY bm25(items_fts), items.sort_title COLLATE NOCASE, items.id LIMIT ?3`
		args = append(args, match)
	}

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search items: %w", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan item id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search items: %w", err)
	}
	return ids, nil
}
