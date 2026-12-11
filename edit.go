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
		p.View, p.Title = "edit", "Edit comment"
		if p.Target.Story() {
			p.Title = "Edit title"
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

// An edit replaces exactly one field. The original URL, discussion text,
// author, votes and publication time never come from the form.
func (q *request) changeItem(path string, f url.Values) error {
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
	var replacement, words string
	if path == "/edit" {
		if it.Story() {
			replacement, err = storyTitle(f)
			words = strings.Join(terms(replacement), " ")
		} else {
			replacement, err = commentText(f)
		}
		if err != nil {
			return err
		}
		// Original bodies can live on another Redis instance. Avoid a
		// write even on the first edit when the form was left unchanged.
		current := it.Text
		if it.Story() {
			current = it.Title
		}
		if replacement == current && f.Get("version") == num(it.Version) && q.Now-it.Time < editWindow {
			return q.redirect(it.Link())
		}
	} else if f.Get("confirm") != "yes" {
		return bad("Confirm deletion first.")
	}
	_, err = q.run(moderate, path[1:], q.Now, q.viewer(), id,
		strings.Join(terms(it.Title), " "), f.Get("version"), replacement, words)
	if err != nil {
		return err
	}
	if path == "/delete" {
		if err := q.purgeBody(id); err != nil {
			return err
		}
		if it.Story() {
			return q.redirect("/")
		}
	}
	return q.redirect(it.Link())
}
