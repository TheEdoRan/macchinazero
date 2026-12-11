package main

import (
	"net/url"
	"strings"
)

const editWindow = 24 * 60 * 60

// These predicates control the links and forms. Redis repeats the checks
// at commit time, including the case where a first reply just arrived.
func (r row) ownsItem() bool {
	return r.User != nil && r.Item.Status == "live" && r.Item.Author == r.User.Name
}

func (r row) CanEdit() bool {
	return r.ownsItem() && r.Now-r.Item.Time < editWindow
}

func (r row) CanDelete() bool {
	if !r.Item.Story() {
		return r.ownsItem()
	}
	return r.CanEdit() && !r.Item.HasComments
}

func (p *page) authorForm(path, rawID string) error {
	id, err := parseID(rawID)
	if err != nil {
		return err
	}
	p.Target, err = p.get(id, "")
	if err != nil {
		return err
	}
	r := row{p, p.Target}
	if !r.ownsItem() {
		return missing()
	}
	if path == "/edit" {
		if !r.CanEdit() {
			return bad("You can edit for 24 hours after posting.")
		}
		p.View, p.Title = "edit-comment", "Edit comment"
		if p.Target.Story() {
			p.View, p.Title = "edit", "Edit story"
			return p.loadPins(p.Target, false)
		}
	} else {
		if !r.CanDelete() {
			return bad("You can delete a story within 24 hours and only before its first comment.")
		}
		p.View, p.Title = "delete", "Delete comment"
		if p.Target.Story() {
			p.Title = "Delete story"
		}
	}
	return nil
}

// A draft lives only in this response. Preserve the version the author
// started from so previewing can never bypass the stale-edit check.
func (q *request) previewComment(f url.Values) error {
	p := &page{request: q, Path: "/edit", Message: "Not saved"}
	if err := p.authorForm(p.Path, f.Get("id")); err != nil {
		return err
	}
	if p.Target.Story() {
		return missing()
	}
	if f.Get("version") != num(p.Target.Version) {
		return bad("This comment changed. Reload before continuing.")
	}
	text, err := commentText(f)
	if err != nil {
		return err
	}
	p.Target.Text = text
	return q.render(200, p)
}

func (q *request) afterEdit(it *item) error {
	if it.Story() {
		return q.redirect(it.Link())
	}
	return q.redirect("/edit?id=" + num(it.ID) + "&saved=" + num(it.Version))
}

// Keep the URL, community, author and publication time from the original.
// Older story forms post only the title. Missing text must preserve the
// existing body, while an explicit empty value can clear it on a link.
func (q *request) changeItem(path string, f url.Values) error {
	if path == "/edit" && f.Get("action") == "preview" {
		return q.previewComment(f)
	}
	id, err := parseID(f.Get("id"))
	if err != nil {
		return err
	}
	it, err := q.get(id, "")
	if err != nil {
		return err
	}
	if it.Status != "live" || it.Author != q.viewer() {
		return missing()
	}
	args := []any{path[1:], q.Now, q.viewer(), id, strings.Join(terms(it.Title), " "), f.Get("version")}
	if path == "/edit" {
		unchanged := false
		if it.Story() {
			title, err := storyTitle(f)
			if err != nil {
				return err
			}
			args = append(args, title, strings.Join(terms(title), " "))
			unchanged = title == it.Title
			if f.Has("text") {
				text, err := storyText(f.Get("text"), it.URL)
				if err != nil {
					return err
				}
				if text != it.Text {
					args = append(args, text)
					unchanged = false
				}
			}
		} else {
			text, err := commentText(f)
			if err != nil {
				return err
			}
			args = append(args, text)
			unchanged = text == it.Text
		}
		// Avoid a write and guest cache eviction for unmodified forms.
		if unchanged && f.Get("version") == num(it.Version) && q.Now-it.Time < editWindow {
			return q.afterEdit(it)
		}
	} else if f.Get("confirm") != "yes" {
		return bad("Confirm deletion first.")
	}
	result, err := q.run(moderate, args...)
	if err != nil {
		return err
	}
	if path == "/edit" {
		if result == "edited" {
			it.Version++
		}
		return q.afterEdit(it)
	}
	if err := q.purgeBody(id); err != nil {
		return err
	}
	if it.Story() {
		return q.redirect("/")
	}
	return q.redirect(it.Link())
}
