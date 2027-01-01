package catalog

import (
	"crypto/rand"
	"sync"
	"time"
)

// receiptAge is how long an Add can be undone.
const receiptAge = time.Hour

// receiptID names a user's receipt, so no one else can find it.
type receiptID struct {
	operator bool // a Service without For
	userID   int64
	key      string
}

func newReceiptID(viewer *int64, key string) receiptID {
	if viewer == nil {
		return receiptID{operator: true, key: key}
	}
	return receiptID{userID: *viewer, key: key}
}

type storedReceipt struct {
	Receipt
	at time.Time
}

// receipts holds recent adds in memory. Losing them in a restart loses only
// the chance to undo. The lock is held while an Add or Undo runs, so a
// repeated Add waits for the first and finds its receipt.
type receipts struct {
	mu   sync.Mutex
	byID map[receiptID]storedReceipt
}

func (rs *receipts) find(viewer *int64, key string) (Receipt, bool) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	r, ok := rs.get(newReceiptID(viewer, key))
	return r.Receipt, ok
}

// get finds a receipt that hasn't expired, with the lock held.
func (rs *receipts) get(id receiptID) (storedReceipt, bool) {
	r, ok := rs.byID[id]
	if !ok || time.Since(r.at) > receiptAge {
		return storedReceipt{}, false
	}
	return r, true
}

// add runs save and keeps a receipt for it, unless there's already one that
// isn't undone.
func (rs *receipts) add(viewer *int64, in AddInput, save func() (Saved, error)) (Receipt, error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	key := in.Key
	if key == "" {
		key = rand.Text()
	}
	id := newReceiptID(viewer, key)
	if r, ok := rs.get(id); ok && !r.Undone {
		return r.Receipt, nil
	}
	saved, err := save()
	if err != nil {
		return Receipt{}, err
	}
	for old, r := range rs.byID {
		if time.Since(r.at) > receiptAge {
			delete(rs.byID, old)
		}
	}
	if rs.byID == nil {
		rs.byID = map[receiptID]storedReceipt{}
	}
	r := Receipt{Key: key, Input: in, Saved: saved}
	rs.byID[id] = storedReceipt{r, time.Now()}
	return r, nil
}

// update runs fn on a receipt, keeping its changes if it succeeds. It returns
// ErrNotFound when there isn't one, or it's undone.
func (rs *receipts) update(viewer *int64, key string, fn func(*Receipt) error) (Receipt, error) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	id := newReceiptID(viewer, key)
	r, ok := rs.get(id)
	if !ok || r.Undone {
		return Receipt{}, ErrNotFound
	}
	if err := fn(&r.Receipt); err != nil {
		return Receipt{}, err
	}
	rs.byID[id] = r
	return r.Receipt, nil
}
