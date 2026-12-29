package communication

import (
	"html"
	"strings"
)

// The sanitizer and tokenizer below are a dependency-free port of
// core\communication\template\support\HtmlSanitizer + ext-dom behavior: a
// small HTML tokenizer that streams start/self-closing/end tags and text, and
// a whitelist filter that re-emits allowed tags with sanitized attributes.

type htmlTokenType int

const (
	htmlTokenizerText htmlTokenType = iota
	htmlTokenizerStartTag
	htmlTokenizerSelfClosingTag
	htmlTokenizerEndTag
	htmlTokenizerComment
	htmlTokenizerEOF
)

type htmlAttr struct {
	Key string
	Val string
}

type htmlToken struct {
	Type htmlTokenType
	Data string
	Attr []htmlAttr
}

type htmlTokenizer struct {
	input string
	pos   int
}

func newHTMLTokenizer(input string) *htmlTokenizer {
	return &htmlTokenizer{input: input}
}

func (t *htmlTokenizer) Next() htmlToken {
	if t.pos >= len(t.input) {
		return htmlToken{Type: htmlTokenizerEOF}
	}
	if t.input[t.pos] != '<' {
		start := t.pos
		t.pos++
		for t.pos < len(t.input) && t.input[t.pos] != '<' {
			t.pos++
		}
		return htmlToken{Type: htmlTokenizerText, Data: t.input[start:t.pos]}
	}

	// A '<' that does not open a tag or comment is literal text.
	next := byte(0)
	if t.pos+1 < len(t.input) {
		next = t.input[t.pos+1]
	}
	if next == '!' {
		if strings.HasPrefix(t.input[t.pos:], "<!--") {
			end := strings.Index(t.input[t.pos+4:], "-->")
			if end < 0 {
				t.pos = len(t.input)
				return htmlToken{Type: htmlTokenizerEOF}
			}
			t.pos += 4 + end + 3
			return htmlToken{Type: htmlTokenizerComment}
		}
		if strings.HasPrefix(strings.ToLower(t.input[t.pos:]), "<!doctype") {
			end := strings.Index(t.input[t.pos:], ">")
			if end < 0 {
				t.pos = len(t.input)
				return htmlToken{Type: htmlTokenizerEOF}
			}
			t.pos += end + 1
			return htmlToken{Type: htmlTokenizerComment}
		}
	}
	if next != '/' && !isHTMLNameStart(next) {
		start := t.pos
		t.pos++
		return htmlToken{Type: htmlTokenizerText, Data: t.input[start:t.pos]}
	}

	start := t.pos
	t.pos++ // consume '<'
	isEnd := false
	if t.pos < len(t.input) && t.input[t.pos] == '/' {
		isEnd = true
		t.pos++
	}
	nameStart := t.pos
	for t.pos < len(t.input) && isHTMLNameChar(t.input[t.pos]) {
		t.pos++
	}
	name := t.input[nameStart:t.pos]
	if name == "" {
		// Treated as literal text like '<' followed by invalid characters.
		return htmlToken{Type: htmlTokenizerText, Data: t.input[start : start+1]}
	}
	if isEnd {
		// Skip to '>'.
		for t.pos < len(t.input) && t.input[t.pos] != '>' {
			t.pos++
		}
		if t.pos < len(t.input) {
			t.pos++
		}
		return htmlToken{Type: htmlTokenizerEndTag, Data: name}
	}

	attrs := make([]htmlAttr, 0, 4)
	selfClosing := false
	for t.pos < len(t.input) {
		// Skip whitespace.
		for t.pos < len(t.input) && isHTMLSpace(t.input[t.pos]) {
			t.pos++
		}
		if t.pos >= len(t.input) {
			break
		}
		if t.input[t.pos] == '>' {
			t.pos++
			break
		}
		if t.input[t.pos] == '/' {
			if t.pos+1 < len(t.input) && t.input[t.pos+1] == '>' {
				selfClosing = true
				t.pos += 2
				break
			}
			t.pos++
			continue
		}
		// Attribute name.
		keyStart := t.pos
		for t.pos < len(t.input) && !isHTMLSpace(t.input[t.pos]) && t.input[t.pos] != '=' && t.input[t.pos] != '>' && t.input[t.pos] != '/' {
			t.pos++
		}
		key := t.input[keyStart:t.pos]
		if key == "" {
			t.pos++
			continue
		}
		// Skip whitespace before '='.
		for t.pos < len(t.input) && isHTMLSpace(t.input[t.pos]) {
			t.pos++
		}
		value := ""
		if t.pos < len(t.input) && t.input[t.pos] == '=' {
			t.pos++
			for t.pos < len(t.input) && isHTMLSpace(t.input[t.pos]) {
				t.pos++
			}
			if t.pos < len(t.input) && (t.input[t.pos] == '"' || t.input[t.pos] == '\'') {
				quote := t.input[t.pos]
				t.pos++
				valStart := t.pos
				for t.pos < len(t.input) && t.input[t.pos] != quote {
					t.pos++
				}
				value = t.input[valStart:t.pos]
				if t.pos < len(t.input) {
					t.pos++
				}
			} else {
				valStart := t.pos
				for t.pos < len(t.input) && !isHTMLSpace(t.input[t.pos]) && t.input[t.pos] != '>' {
					t.pos++
				}
				value = t.input[valStart:t.pos]
			}
		}
		attrs = append(attrs, htmlAttr{Key: key, Val: html.UnescapeString(value)})
	}

	tokenType := htmlTokenizerStartTag
	if selfClosing {
		tokenType = htmlTokenizerSelfClosingTag
	}
	return htmlToken{Type: tokenType, Data: name, Attr: attrs}
}

func isHTMLNameStart(char byte) bool {
	return (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
}

func isHTMLNameChar(char byte) bool {
	return isHTMLNameStart(char) || (char >= '0' && char <= '9') || char == '-' || char == ':' || char == '_'
}

func isHTMLSpace(char byte) bool {
	return char == ' ' || char == '\t' || char == '\n' || char == '\r' || char == '\f'
}

// --- HTML whitelist sanitizer ---

var sanitizerAllowedTags = map[string]bool{
	"p": true, "span": true, "strong": true, "b": true, "em": true, "i": true,
	"br": true, "ul": true, "ol": true, "li": true, "a": true, "code": true,
	"pre": true, "div": true, "blockquote": true,
}

var sanitizerAllowedAttrs = map[string]bool{
	"href": true, "title": true, "class": true,
}

var sanitizerDropTags = map[string]bool{
	"script": true, "style": true, "iframe": true, "object": true,
	"embed": true, "link": true, "meta": true, "form": true,
	"input": true, "button": true,
}

var sanitizerVoidTags = map[string]bool{
	"br": true, "input": true, "img": true, "hr": true, "meta": true,
	"link": true, "embed": true, "area": true, "base": true, "col": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

func isSafeHref(url string) bool {
	trimmed := strings.TrimSpace(url)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") {
		return true
	}
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "http:") || strings.HasPrefix(lower, "https:") || strings.HasPrefix(lower, "mailto:")
}

// SanitizeHTML applies the Inbox HTML whitelist: allowed formatting tags keep
// their href/title/class attributes (with href URL scheme checks), dangerous
// tags are removed entirely and unknown tags are unwrapped to their text.
func SanitizeHTML(input string) string {
	if input == "" {
		return input
	}
	tokenizer := newHTMLTokenizer(input)
	var out strings.Builder
	skipDepth := 0
	for {
		token := tokenizer.Next()
		if token.Type == htmlTokenizerEOF {
			break
		}
		switch token.Type {
		case htmlTokenizerText:
			if skipDepth == 0 {
				out.WriteString(token.Data)
			}
		case htmlTokenizerStartTag, htmlTokenizerSelfClosingTag:
			tag := strings.ToLower(token.Data)
			if sanitizerDropTags[tag] {
				if token.Type == htmlTokenizerStartTag && !sanitizerVoidTags[tag] {
					skipDepth++
				}
				continue
			}
			if skipDepth > 0 {
				continue
			}
			if !sanitizerAllowedTags[tag] {
				continue
			}
			out.WriteString("<")
			out.WriteString(tag)
			for _, attr := range token.Attr {
				name := strings.ToLower(attr.Key)
				if !sanitizerAllowedAttrs[name] {
					continue
				}
				if name == "href" && !isSafeHref(attr.Val) {
					continue
				}
				out.WriteString(" ")
				out.WriteString(name)
				out.WriteString(`="`)
				out.WriteString(escapeAttribute(attr.Val))
				out.WriteString(`"`)
			}
			out.WriteString(">")
		case htmlTokenizerEndTag:
			tag := strings.ToLower(token.Data)
			if sanitizerDropTags[tag] {
				if skipDepth > 0 {
					skipDepth--
				}
				continue
			}
			if skipDepth > 0 {
				continue
			}
			if !sanitizerAllowedTags[tag] || sanitizerVoidTags[tag] {
				continue
			}
			out.WriteString("</")
			out.WriteString(tag)
			out.WriteString(">")
		}
	}
	return out.String()
}

func escapeAttribute(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "\"", "&quot;", "<", "&lt;", ">", "&gt;")
	return replacer.Replace(value)
}
