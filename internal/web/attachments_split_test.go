package web

import (
	"testing"

	"github.com/zmeel/notities/internal/store"
)

func TestSplitInTextFoldsOnlyPicturesInTheText(t *testing.T) {
	photo := store.Attachment{ID: 1, Filename: "foto.png", MimeType: "image/png"}
	other := store.Attachment{ID: 2, Filename: "plan.png", MimeType: "image/png"}
	list := store.Attachment{ID: 3, Filename: "lijst.txt", MimeType: "text/plain"}
	content := "![foto](/files/1/foto.png)\n[lijst](/files/3/lijst.txt)"
	apart, inText := splitInText(content, []store.Attachment{photo, other, list})
	if len(inText) != 1 || inText[0].ID != 1 {
		t.Errorf("in text = %v, want only the photo", inText)
	}
	if len(apart) != 2 || apart[0].ID != 2 || apart[1].ID != 3 {
		t.Errorf("apart = %v, want the other picture and the text file", apart)
	}
}
