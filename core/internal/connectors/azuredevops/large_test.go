package azuredevops

import (
	"strings"
	"testing"

	"github.com/davidemaggi/tolarix/core/internal/connectors"
	"github.com/davidemaggi/tolarix/core/internal/engine"
	"github.com/davidemaggi/tolarix/core/internal/model"
)

// An attachment too large for one push is left out instead of failing the
// whole mirror; the page shows its name (the Obsidian Master has no address).
func TestMirrorSkipsAttachmentsTooLargeToPush(t *testing.T) {
	old := maxPushBytes
	maxPushBytes = 4096 + 4 // files of up to 3 bytes: shot.png (8 bytes) is too large
	t.Cleanup(func() { maxPushBytes = old })
	f := newFake(t)
	seedWiki(f)
	h := newHarness(t, f)
	tr := h.run(engine.Options{})

	if got := f.file("main", "/wiki/Mirror/.attachments/shot.png"); got != "" {
		t.Fatalf("oversized attachment pushed: %q", got)
	}
	page := f.file("main", "/wiki/Mirror/Guide/Getting-Started.md")
	if !strings.Contains(page, "shot.png") || strings.Contains(page, ".attachments") {
		t.Fatalf("page = %q", page)
	}
	found := false
	for _, w := range tr.Warnings {
		if w.Code == "attachment-too-large" {
			found = true
			if !strings.Contains(w.Message, `"shot.png"`) || !strings.Contains(w.Message, "only its name is shown") {
				t.Fatalf("warning = %q", w.Message)
			}
		}
	}
	if !found {
		t.Fatalf("no attachment-too-large warning: %+v", tr.Warnings)
	}
}

// With an address in the Master, the page links to the original instead.
func TestEncodeLinksTooLargeAttachmentsToTheMaster(t *testing.T) {
	tree := model.NewTree()
	big := model.HashString("big")
	small := model.HashString("small")
	tree.Attachments[big] = &model.Attachment{Hash: big, Name: "Demo.mkv", Size: 60 << 20,
		WebURL: "https://wiki.example.com/download/attachments/1/Demo.mkv?version=1"}
	tree.Attachments[small] = &model.Attachment{Hash: small, Name: "a.png", Size: 10}
	p := &model.Page{ID: "1", Name: "Home", Title: "Home", Attachments: []string{big, small},
		Body: "![Demo.mkv](" + model.AttachmentLink(big) + ") and ![a](" + model.AttachmentLink(small) + ")\n\n" +
			"<table><tr><td><a href=\"" + model.AttachmentLink(big) + "\">video</a></td></tr></table>\n"}
	tree.Add(p)

	fm := &Format{MaxAttachment: 16 << 20}
	var ws connectors.Warnings
	l := fm.Layout(tree, "Mirror", &ws)
	if _, ok := l.Attachments[big]; ok {
		t.Fatal("oversized attachment placed")
	}
	if _, ok := l.Attachments[small]; !ok {
		t.Fatal("small attachment not placed")
	}
	out, err := fm.Encode(p, l, &ws)
	if err != nil {
		t.Fatal(err)
	}
	body := string(out)
	for _, want := range []string{
		"[Demo.mkv](https://wiki.example.com/download/attachments/1/Demo.mkv?version=1) and ![a](./.attachments/a.png)",
		`href="https://wiki.example.com/download/attachments/1/Demo.mkv?version=1"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body lacks %q:\n%s", want, body)
		}
	}
	if len(ws.List) != 2 || ws.List[0].Code != "attachment-too-large" ||
		!strings.Contains(ws.List[0].Message, "links to the original in the Master") {
		t.Fatalf("warnings = %+v", ws.List)
	}

	// Without a limit (local folder export) everything is placed.
	if l := (&Format{}).Layout(tree, "Mirror", connectors.Discard); len(l.Attachments) != 2 {
		t.Fatalf("attachments = %v", l.Attachments)
	}
}
