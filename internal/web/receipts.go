package web

import (
	"net/url"
	"sync"
	"time"

	"github.com/belak/magpie/internal/catalog"
)

// receiptAge is how long a save can be undone.
const receiptAge = time.Hour

// receipt remembers one save from the setup page, for its confirmation and
// Undo.
type receipt struct {
	ID         string
	UserID     int64
	Kind       string
	Copy       bool   // a copy was saved, rather than a wish
	Format     string // as chosen
	HasFormats bool   // the kind has formats to choose from
	Saved      catalog.Saved
	Form       url.Values // as submitted, for going back to it
	Kept       bool       // the cleared wishes were put back
	Undone     bool
	at         time.Time
}

// receipts holds recent saves in memory. Losing them in a restart loses
// only the chance to undo. The lock is held while a save or Undo runs, so a
// repeated submit waits for the first and finds its receipt.
type receipts struct {
	mu   sync.Mutex
	byID map[string]receipt
}

// find returns a user's receipt.
func (rs *receipts) find(id string, userID int64) (receipt, bool) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.get(id, userID)
}

// get is find with the lock held.
func (rs *receipts) get(id string, userID int64) (receipt, bool) {
	r, ok := rs.byID[id]
	if !ok || r.UserID != userID || time.Since(r.at) > receiptAge {
		return receipt{}, false
	}
	return r, true
}

// save runs fn and keeps the receipt it returns, unless id was already
// saved and not undone.
func (rs *receipts) save(id string, userID int64, fn func() (receipt, error)) error {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if r, ok := rs.get(id, userID); ok && !r.Undone {
		return nil
	}
	r, err := fn()
	if err != nil {
		return err
	}
	r.ID, r.UserID, r.at = id, userID, time.Now()
	for old, o := range rs.byID {
		if time.Since(o.at) > receiptAge {
			delete(rs.byID, old)
		}
	}
	if rs.byID == nil {
		rs.byID = map[string]receipt{}
	}
	rs.byID[id] = r
	return nil
}

// update runs fn on a receipt that isn't undone, keeping its changes if it
// succeeds. ok is false when there isn't one.
func (rs *receipts) update(id string, userID int64, fn func(*receipt) error) (ok bool, err error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	r, ok := rs.get(id, userID)
	if !ok || r.Undone {
		return false, nil
	}
	if err := fn(&r); err != nil {
		return true, err
	}
	rs.byID[id] = r
	return true, nil
}
