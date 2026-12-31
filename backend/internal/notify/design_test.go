package notify

import (
	"strings"
	"testing"
)

func TestEmailDesign(t *testing.T) {
	e := decodeEmail("subject", Email{
		Heading: "Hello <script>alert(1)</script>", Intro: "One\n\nTwo", Note: "Line 1\nLine 2",
		Facts: [][2]string{{"Order", "BE-123456"}}, Button: "Open", Link: "http://localhost:5173/reset#abc_-1",
	}.Encode())

	html, err := e.html()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script>") {
		t.Error("a name must never become code")
	}
	for _, want := range []string{"BE-123456", `href="http://localhost:5173/reset#abc_-1"`, "Line 1<br>Line 2"} {
		if !strings.Contains(html, want) {
			t.Errorf("the design is missing %q", want)
		}
	}
	if !strings.Contains(e.text(), "Open: http://localhost:5173/reset#abc_-1") {
		t.Errorf("the plain version has no link: %s", e.text())
	}
	if plain := decodeEmail("Subject", "just text"); plain.Heading != "Subject" || plain.Intro != "just text" {
		t.Errorf("plain text: %+v", plain)
	}
}
