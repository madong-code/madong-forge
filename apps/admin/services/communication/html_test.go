package communication

import (
	"strings"
	"testing"
)

func TestSanitizeHTMLWhitelist(t *testing.T) {
	input := `<div class="box" style="color:red" data-x="1"><p onclick="evil()">Hello <strong>world</strong><br><script>alert(1)</script></p>` +
		`<iframe src="https://evil"></iframe><a href="javascript:alert(2)" title="t">bad</a>` +
		`<a href="https://a.example/x?y=1&amp;z=2" class="link">good</a><img src=x onerror=alert(3)><unknown-tag>kept text</unknown-tag></div>`
	output := SanitizeHTML(input)
	for _, bad := range []string{"script", "onclick", "onerror", "javascript:", "iframe", "style=", "data-x", "unknown-tag", "<img"} {
		if strings.Contains(strings.ToLower(output), bad) {
			t.Errorf("output still contains %q: %s", bad, output)
		}
	}
	for _, good := range []string{`<div class="box">`, `<p>`, `<strong>world</strong>`, `<br>`, `kept text`, `href="https://a.example/x?y=1&amp;z=2"`, `title="t"`} {
		if !strings.Contains(output, good) {
			t.Errorf("output missing %q: %s", good, output)
		}
	}
	if strings.Contains(output, `href="javascript:alert(2)"`) {
		t.Errorf("unsafe href survived: %s", output)
	}
}

func TestSanitizeHTMLDropsNestedScriptBody(t *testing.T) {
	output := SanitizeHTML(`<p>a<script><b>hidden</b></script>b</p>`)
	if output != "<p>ab</p>" {
		t.Errorf("output = %q", output)
	}
}

func TestSanitizeHTMLAllowsSafeHrefSchemes(t *testing.T) {
	for _, href := range []string{"#top", "/relative", "http://x", "https://x", "mailto:a@b.c"} {
		output := SanitizeHTML(`<a href="` + href + `">x</a>`)
		if !strings.Contains(output, `href="`+href+`"`) {
			t.Errorf("href %q dropped: %s", href, output)
		}
	}
	for _, href := range []string{"javascript:alert(1)", "data:text/html,x", "vbscript:x"} {
		output := SanitizeHTML(`<a href="` + href + `">x</a>`)
		if strings.Contains(output, "href=") {
			t.Errorf("href %q survived: %s", href, output)
		}
	}
}
