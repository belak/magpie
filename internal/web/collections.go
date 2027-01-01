package web

import (
	"errors"
	"net/http"
	"slices"

	"github.com/belak/magpie/internal/catalog"
)

// collectionFormData backs the pages that create and edit a collection.
type collectionFormData struct {
	ID     int64 // 0 for a new one
	Name   string
	Label  string
	Kind   string
	Kinds  []catalog.Kind
	Empty  bool // it has no items, so its kind can change and it can go
	Errors formErrors

	Viewer  int64 // the signed-in user's ID
	CanEdit bool
	Members []catalog.Member // by user ID
	Others  []catalog.User   // who could be added, by user ID
}

// canRemove reports whether the viewer can take out a member. Anyone can
// leave, except the last editor.
func (d collectionFormData) canRemove(m catalog.Member) bool {
	return (d.CanEdit || m.ID == d.Viewer) && !catalog.OnlyEditor(d.Members, m.ID)
}

// otherRole is the role a member could change to, and the button for it.
func otherRole(m catalog.Member) (role catalog.Role, button string) {
	if m.Role == catalog.Editor {
		return catalog.Viewer, "Make viewer"
	}
	return catalog.Editor, "Make editor"
}

func roleLabel(role catalog.Role) string {
	if role == catalog.Editor {
		return "Editor"
	}
	return "Viewer"
}

// personOption names a user in a list of choices: "Dan (dan@example.com)".
func personOption(u catalog.User) string {
	name, id := u.DisplayName(), u.Identifier()
	if name == id {
		return name
	}
	return name + " (" + id + ")"
}

func memberPath(collectionID, userID int64) string {
	return collectionPath(collectionID, "/members/"+idText(userID)+"/remove")
}

// membersPath is the page with the members on it.
func (d collectionFormData) membersPath() string {
	if d.CanEdit {
		return collectionPath(d.ID, "/edit")
	}
	return collectionPath(d.ID, "/members")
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
	v := viewerFrom(r.Context())
	s.render(w, r, http.StatusOK, s.page(r, "Collections", collectionList(v.mine(), v.shared(), s.cfg.Kinds)))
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

// membersPage shows who's in a collection to someone who can only look at
// it. Editors have it on the edit page.
func (s *server) membersPage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadVisibleCollection(w, r)
	switch {
	case !ok:
	case d.CanEdit:
		http.Redirect(w, r, d.membersPath(), http.StatusSeeOther)
	default:
		s.render(w, r, http.StatusOK, s.page(r, d.Label, viewOnlyCollection(d)))
	}
}

// setMember adds someone who has signed in, or changes a member's role.
func (s *server) setMember(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadCollection(w, r)
	if !ok {
		return
	}
	userID, role := parseID(r.PostFormValue("user")), catalog.Role(r.PostFormValue("role"))
	err := s.catalog(r).SetMember(r.Context(), d.ID, userID, role)
	// Always the members page, in case they can't edit anymore.
	s.collectionSaved(w, r, d, collectionPath(d.ID, "/members"), err)
}

// removeMember asks first, then removes a member, who can be the viewer.
func (s *server) removeMember(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadVisibleCollection(w, r)
	if !ok {
		return
	}
	userID := parseID(r.PathValue("user"))
	i := slices.IndexFunc(d.Members, func(m catalog.Member) bool { return m.ID == userID })
	if i < 0 || (!d.CanEdit && userID != d.Viewer) {
		http.NotFound(w, r)
		return
	}
	next := d.membersPath()
	if r.PostFormValue("confirm") != "yes" {
		name := d.Members[i].DisplayName()
		page := deleteData{
			Question: "Remove " + name + " from " + d.Name + "?",
			Panel:    "This removes",
			Lines:    []string{personOption(d.Members[i].User) + ", who can no longer see " + d.Name},
			Action:   memberPath(d.ID, userID),
			Button:   "Remove " + name,
			Cancel:   next,
		}
		if userID == d.Viewer {
			page.Question = "Leave " + d.Name + "?"
			page.Lines = []string{"You, until an editor adds you back"}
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

// loadCollection is loadVisibleCollection for changing it: it's a 404 unless
// the viewer is an editor.
func (s *server) loadCollection(w http.ResponseWriter, r *http.Request) (collectionFormData, bool) {
	d, ok := s.loadVisibleCollection(w, r)
	if ok && !d.CanEdit {
		http.NotFound(w, r)
		return collectionFormData{}, false
	}
	return d, ok
}

// loadVisibleCollection reads the {id} path value and the collection. It's a
// 404 unless the viewer is a member.
func (s *server) loadVisibleCollection(w http.ResponseWriter, r *http.Request) (collectionFormData, bool) {
	c, ok := viewerFrom(r.Context()).visible(parseID(r.PathValue("id")))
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
		ID: c.ID, Name: c.Name, Label: c.Label, CanEdit: c.CanEdit, Kind: c.Kind, Kinds: s.cfg.Kinds.All(), Empty: !used,
		Viewer: viewerFrom(r.Context()).User.ID, Members: members,
		Others: slices.DeleteFunc(users, func(u catalog.User) bool {
			return slices.ContainsFunc(members, func(m catalog.Member) bool { return m.ID == u.ID })
		}),
	}, true
}
