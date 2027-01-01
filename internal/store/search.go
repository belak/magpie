package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/belak/magpie/internal/store/db"
)

// SearchFilter narrows SearchItemIDs. Visible and In fail closed: nil or
// empty matches nothing.
//
// Show matches items by their copies and wishes, and "" matches them all.
// Hidden inverts In and Show together, matching what they leave out of
// Visible. ShowUpgrade matches copies worth upgrading with no better copy of
// the same item or TV season.
//
// Upgrades lists each kind's formats worth upgrading, for ShowUpgrade.
type SearchFilter struct {
	Text     string
	Visible  []int64 // collections the viewer can see; always applies
	In       []int64 // the chosen ones; inverted by Hidden, along with Show
	Show     string
	Hidden   bool
	Upgrades map[string][]string
	Limit    int
}

// Values for SearchFilter.Show.
const (
	ShowWishlist = "wishlist"
	ShowOwned    = "owned"
	ShowUnowned  = "unowned"
	ShowUpgrade  = "upgrade"
)

var (
	dropApostrophes = strings.NewReplacer("'", "", "’", "", "‘", "", "ʼ", "", "`", "")
	spellAmpersands = strings.NewReplacer("&", " and ")
)

// words splits text at spaces and punctuation, except that apostrophes
// don't split: "Ocean's" is "oceans". Only letters, digits, and combining
// marks survive. The tokenizer strips accents itself.
func words(text string) []string {
	return strings.FieldsFunc(dropApostrophes.Replace(strings.ToLower(text)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
}

// MatchExpr turns free text into an FTS5 query that prefix-matches every
// word. User input can never produce FTS5 syntax.
func MatchExpr(input string) string {
	terms := words(input)
	for i, w := range terms {
		terms[i] = `"` + w + `"*`
	}
	return strings.Join(terms, " AND ")
}

// exactKey is text as one word, for comparing whole titles.
func exactKey(text string) string {
	return strings.Join(words(spellAmpersands.Replace(text)), "")
}

// SearchText is what an item can be found by.
type SearchText struct {
	Titles []string // the title and sort title, which also match exactly
	Year   string
	Other  []string // notes and kind details
}

// text is everything to index: each line as written, then with "&" spelled
// out, each space-separated part as one word ("walle", "swat"), and
// neighboring words joined ("starwars").
func (t SearchText) text() string {
	out := []string{t.Year}
	for _, line := range slices.Concat(t.Titles, t.Other) {
		out = append(out, line)
		spelled := spellAmpersands.Replace(line)
		ws := words(spelled)
		out = append(out, ws...)
		for i := 1; i < len(ws); i++ {
			out = append(out, ws[i-1]+ws[i])
		}
		for part := range strings.FieldsSeq(spelled) {
			out = append(out, strings.Join(words(part), ""))
		}
	}
	return strings.Join(out, "\n")
}

// exact is the whole titles, alone and with the year.
func (t SearchText) exact() string {
	var out []string
	for _, title := range t.Titles {
		if key := exactKey(title); key != "" {
			out = append(out, key, key+t.Year)
		}
	}
	return strings.Join(out, " ")
}

// IndexItem replaces the search text for an item.
func IndexItem(ctx context.Context, q db.DBTX, itemID int64, text SearchText) error {
	if err := UnindexItem(ctx, q, itemID); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx,
		"INSERT INTO items_fts (rowid, text, exact) VALUES (?, ?, ?)",
		itemID, text.text(), text.exact()); err != nil {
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

// UnindexedItemIDs lists items with no search text.
func UnindexedItemIDs(ctx context.Context, q db.DBTX) ([]int64, error) {
	rows, err := q.QueryContext(ctx,
		"SELECT id FROM items WHERE id NOT IN (SELECT rowid FROM items_fts) ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list unindexed items: %w", err)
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
		return nil, fmt.Errorf("list unindexed items: %w", err)
	}
	return ids, nil
}

// searchFilters takes the visible (?1) and chosen (?2) collections as JSON
// arrays, show (?4), the formats worth upgrading as a JSON object of kind to
// formats (?5), and hidden (?6). Copies without seasons compare as equal for
// upgrades.
const searchFilters = `
  items.collection_id IN (SELECT value FROM json_each(?1))
  AND ?6 <> (items.collection_id IN (SELECT value FROM json_each(?2))
  AND CASE ?4
    WHEN 'wishlist' THEN EXISTS (SELECT 1 FROM wants w WHERE w.item_id = items.id)
    WHEN 'owned' THEN EXISTS (SELECT 1 FROM copies c WHERE c.item_id = items.id)
    WHEN 'unowned' THEN NOT EXISTS (SELECT 1 FROM copies c WHERE c.item_id = items.id)
    WHEN 'upgrade' THEN EXISTS (
      SELECT 1 FROM copies c
      WHERE c.item_id = items.id
        AND c.format IN (SELECT value FROM json_each(?5, '$.' || items.kind))
        AND NOT EXISTS (
          SELECT 1 FROM copies better
          WHERE better.item_id = items.id
            AND json_extract(better.details, '$.season') IS json_extract(c.details, '$.season')
            AND coalesce(better.format, '') NOT IN ('', 'Other', 'Digital')
            AND better.format NOT IN (SELECT value FROM json_each(?5, '$.' || items.kind))))
    ELSE TRUE
  END)`

// jsonIDs is ids as a JSON array, never null.
func jsonIDs(ids []int64) (string, error) {
	if ids == nil {
		ids = []int64{}
	}
	out, err := json.Marshal(ids)
	return string(out), err
}

// SearchItemIDs returns matching item IDs, best match first when there is
// search text and by sort title otherwise. The first exact of them have the
// search text as their whole title.
func SearchItemIDs(ctx context.Context, q db.DBTX, f SearchFilter) (ids []int64, exact int, err error) {
	upgrades, err := json.Marshal(f.Upgrades)
	if err != nil {
		return nil, 0, fmt.Errorf("encode upgrades: %w", err)
	}
	visible, err := jsonIDs(f.Visible)
	if err != nil {
		return nil, 0, fmt.Errorf("encode visible collections: %w", err)
	}
	in, err := jsonIDs(f.In)
	if err != nil {
		return nil, 0, fmt.Errorf("encode chosen collections: %w", err)
	}
	var (
		query string
		args  = []any{visible, in, f.Limit, f.Show, string(upgrades), f.Hidden}
	)
	if match := MatchExpr(f.Text); match == "" {
		query = `SELECT items.id, 0 FROM items WHERE ` + searchFilters + `
			ORDER BY items.sort_title COLLATE NATURAL_TITLE, items.id LIMIT ?3`
	} else {
		query = `SELECT items.id,
				items.id IN (SELECT rowid FROM items_fts WHERE items_fts MATCH ?8) AS is_exact
			FROM items_fts
			JOIN items ON items.id = items_fts.rowid
			WHERE items_fts MATCH ?7 AND ` + searchFilters + `
			ORDER BY is_exact DESC, bm25(items_fts), items.sort_title COLLATE NATURAL_TITLE, items.id LIMIT ?3`
		args = append(args, `text : (`+match+`)`, `exact : "`+exactKey(f.Text)+`"`)
	}

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("search items: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var isExact bool
		if err := rows.Scan(&id, &isExact); err != nil {
			return nil, 0, fmt.Errorf("scan item id: %w", err)
		}
		ids = append(ids, id)
		if isExact {
			exact++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("search items: %w", err)
	}
	return ids, exact, nil
}
