package store

import (
	"context"
	"testing"
)

func TestLinkPreviews(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	preview := LinkPreview{URL: "https://example.com/a", Title: "A", Site: "example.com",
		ImageSHA256: "abc", ImageType: "image/png"}
	if err := s.SaveLinkPreview(ctx, preview); err != nil {
		t.Fatal(err)
	}
	previews, err := s.LinkPreviews(ctx, []string{"https://example.com/a", "https://example.com/b"})
	if err != nil || len(previews) != 1 || previews["https://example.com/a"] != preview {
		t.Fatalf("LinkPreviews = %v, %v", previews, err)
	}
	if mimeType, err := s.LinkImageType(ctx, "abc"); err != nil || mimeType != "image/png" {
		t.Errorf("LinkImageType = %q, %v", mimeType, err)
	}
	if hashes, _ := s.AttachmentHashes(ctx); !hashes["abc"] {
		t.Error("the image of a link preview is not kept by the file cleanup")
	}
}

func TestForgetLinkPreviewKeepsMentionedLinks(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	mustNote(t, s, 0, "[A](https://example.com/a)")
	for _, url := range []string{"https://example.com/a", "https://example.com/b"} {
		_ = s.SaveLinkPreview(ctx, LinkPreview{URL: url})
		if err := s.ForgetLinkPreview(ctx, url); err != nil {
			t.Fatal(err)
		}
	}
	previews, _ := s.LinkPreviews(ctx, []string{"https://example.com/a", "https://example.com/b"})
	if len(previews) != 1 || previews["https://example.com/a"].URL == "" {
		t.Errorf("got %v, want only the preview of the link a note still has", previews)
	}
}
