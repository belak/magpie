package web

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// collectionFormData backs the pages that create and edit a collection.
type collectionFormData struct {
	ID     int64 // 0 for a new one
	Name   string
	Kind   string
	Kinds  []catalog.Kind
	Empty  bool // it has no items, so its kind can change and it can go
	Errors formErrors

	Viewer  int64          // the signed-in user's ID
	Members []catalog.User // by user ID
	Others  []catalog.User // who could be added, by user ID
}

// personName is a user's name, or whatever else identifies them.
func personName(u catalog.User) string {
	return cmp.Or(strings.TrimSpace(u.Name), personID(u))
}

// personID tells apart people with the same name.
func personID(u catalog.User) string {
	return cmp.Or(strings.TrimSpace(u.Email), u.Subject)
}

// personOption names a user in a list of choices: "Dan (dan@example.com)".
func personOption(u catalog.User) string {
	if name, id := personName(u), personID(u); name != id {
		return name + " (" + id + ")"
	}
	return personName(u)
}

func memberPath(collectionID, userID int64) string {
	return collectionPath(collectionID, "/members/"+idText(userID)+"/remove")
}

func (d collectionFormData) heading() string {
	if d.ID == 0 {
		return "New collection"
	}
	return "Edit collection"
}

func collectionPath(id int64, suffix string) string {
	if id == 0 {
		return "/collections"
	}
	return "/collections/" + idText(id) + suffix
}

func (s *server) collectionsPage(w http.ResponseWriter, r *http.Request) {
	rows := viewerFrom(r.Context()).mine()
	s.render(w, r, http.StatusOK, s.page(r, "Collections", collectionList(rows, s.cfg.Kinds)))
}

func (s *server) renderCollection(w http.ResponseWriter, r *http.Request, status int, d collectionFormData) {
	s.render(w, r, status, s.page(r, d.heading(), collectionPage(d)))
}

func (s *server) newCollectionPage(w http.ResponseWriter, r *http.Request) {
	s.renderCollection(w, r, http.StatusOK, collectionFormData{Kinds: s.cfg.Kinds.All(), Empty: true})
}

func (s *server) createCollection(w http.ResponseWriter, r *http.Request) {
	d := collectionFormData{
		Name: r.PostFormValue("name"), Kind: r.PostFormValue("kind"), Kinds: s.cfg.Kinds.All(), Empty: true,
	}
	_, err := s.catalog(r).CreateCollection(r.Context(), d.Name, d.Kind)
	s.collectionSaved(w, r, d, "/collections", err)
}

func (s *server) editCollectionPage(w http.ResponseWriter, r *http.Request) {
	if d, ok := s.loadCollection(w, r); ok {
		s.renderCollection(w, r, http.StatusOK, d)
	}
}

func (s *server) updateCollection(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadCollection(w, r)
	if !ok {
		return
	}
	d.Name = r.PostFormValue("name")
	kind := r.PostFormValue("kind")
	if kind != "" && d.Empty {
		d.Kind = kind
	}
	s.collectionSaved(w, r, d, "/collections", s.catalog(r).UpdateCollection(r.Context(), d.ID, d.Name, kind))
}

// addMember lets someone who has signed in change the collection.
func (s *server) addMember(w http.ResponseWriter, r *http.Request) {
	if d, ok := s.loadCollection(w, r); ok {
		err := s.catalog(r).AddMember(r.Context(), d.ID, parseID(r.PostFormValue("user")))
		s.collectionSaved(w, r, d, collectionPath(d.ID, "/edit"), err)
	}
}

// removeMember asks first, then removes a member, who can be the viewer.
func (s *server) removeMember(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadCollection(w, r)
	if !ok {
		return
	}
	userID := parseID(r.PathValue("user"))
	i := slices.IndexFunc(d.Members, func(u catalog.User) bool { return u.ID == userID })
	if i < 0 {
		http.NotFound(w, r)
		return
	}
	next := collectionPath(d.ID, "/edit")
	if r.PostFormValue("confirm") != "yes" {
		name := personName(d.Members[i])
		page := deleteData{
			Question: "Remove " + name + " from " + d.Name + "?",
			Panel:    "This removes",
			Lines:    []string{personOption(d.Members[i]) + ", who can no longer change " + d.Name},
			Action:   memberPath(d.ID, userID),
			Button:   "Remove " + name,
			Cancel:   next,
		}
		if userID == d.Viewer {
			page.Question = "Leave " + d.Name + "?"
			page.Lines = []string{"You, until another member adds you back"}
			page.Button = "Leave " + d.Name
		}
		s.render(w, r, http.StatusOK, s.page(r, page.Question, deletePage(page)))
		return
	}
	if userID == d.Viewer {
		next = "/collections"
	}
	s.collectionSaved(w, r, d, next, s.catalog(r).RemoveMember(r.Context(), d.ID, userID))
}

// collectionSaved goes to next, or shows the form with err.
func (s *server) collectionSaved(w http.ResponseWriter, r *http.Request, d collectionFormData, next string, err error) {
	if err == nil {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	errs, ok := formErrorsFor(err)
	if !ok {
		s.fail(w, r, err)
		return
	}
	d.Errors = errs
	s.renderCollection(w, r, http.StatusUnprocessableEntity, d)
}

// deleteCollection deletes a collection without items.
func (s *server) deleteCollection(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadCollection(w, r)
	if !ok {
		return
	}
	var err error
	switch confirmed := r.PostFormValue("confirm") == "yes"; {
	case !d.Empty:
		err = catalog.ErrInUse
	case confirmed:
		err = s.catalog(r).DeleteCollection(r.Context(), d.ID)
	default:
		s.render(w, r, http.StatusOK, s.page(r, "Delete "+d.Name, deletePage(deleteData{
			Question: "Delete " + d.Name + "?",
			Lines:    []string{d.Name + ", an empty collection"},
			Action:   collectionPath(d.ID, "/delete"),
			Button:   "Delete " + d.Name,
			Cancel:   collectionPath(d.ID, "/edit"),
		})))
		return
	}
	switch {
	case errors.Is(err, catalog.ErrInUse):
		http.Error(w, "This collection has items, so it can't be deleted.", http.StatusConflict)
	case err != nil:
		s.fail(w, r, err)
	default:
		http.Redirect(w, r, "/collections", http.StatusSeeOther)
	}
}

// loadCollection reads the {id} path value and the collection, for changing
// it: it's a 404 unless the viewer is a member.
func (s *server) loadCollection(w http.ResponseWriter, r *http.Request) (collectionFormData, bool) {
	c, ok := viewerFrom(r.Context()).member(parseID(r.PathValue("id")))
	if !ok {
		http.NotFound(w, r)
		return collectionFormData{}, false
	}
	used, err := s.catalog(r).CollectionInUse(r.Context(), c.ID)
	if err != nil {
		s.fail(w, r, err)
		return collectionFormData{}, false
	}
	members, err := s.catalog(r).Members(r.Context(), c.ID)
	if err != nil {
		s.fail(w, r, err)
		return collectionFormData{}, false
	}
	users, err := s.cfg.Catalog.Users(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return collectionFormData{}, false
	}
	return collectionFormData{
		ID: c.ID, Name: c.Name, Kind: c.Kind, Kinds: s.cfg.Kinds.All(), Empty: !used,
		Viewer: viewerFrom(r.Context()).User.ID, Members: members,
		Others: slices.DeleteFunc(users, func(u catalog.User) bool { return slices.Contains(members, u) }),
	}, true
}
