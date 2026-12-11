package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestCommentFormatting(t *testing.T) {
	for _, tc := range []struct{ text, html string }{
		{"*a* **b**", "<em>a</em> <strong>b</strong>"},
		{"(**ciao**), *sì*!", "(<strong>ciao</strong>), <em>sì</em>!"},
		{"**bold *inside* here**", "<strong>bold <em>inside</em> here</strong>"},
		{"*a **b* c**", "<em>a **b</em> c**"},
		{"* before **bold** *", "* before <strong>bold</strong> *"},
		{"*one\nline*", "*one\nline*"},
		{"*unclosed *good*", "*unclosed <em>good</em>"},
		{"a*b*c  2 * 3 * 4  int *p = *q;", "a*b*c  2 * 3 * 4  int *p = *q;"},
		{"* x * **oops* ****", "* x * **oops* ****"},
		{`\*literal\* and \*\*literal\*\*`, "*literal* and **literal**"},
		{"\\> \\` \\\\ C:\\path", "&gt; ` \\ C:\\path"},
		{"> *quote* <b>", "<q><em>quote</em> &lt;b&gt;</q>"},
		{"`**bold** <x>`", "<code>**bold** &lt;x&gt;</code>"},
		{"    line 1\r\n      2 * 2", "<pre><code>line 1\n  2 * 2</code></pre>"},
		{fence + "*literal*" + fence, "<pre><code>*literal*</code></pre>"},
		{fence + "go\n  <x>\n*no* https://example.com\n" + fence, "<pre><code>  &lt;x&gt;\n*no* https://example.com</code></pre>"},
		{fence + "\n</code></pre>", "<pre><code>&lt;/code&gt;&lt;/pre&gt;</code></pre>"},
	} {
		if got := string(body(tc.text)); got != tc.html {
			t.Errorf("%q => %q, want %q", tc.text, got, tc.html)
		}
	}
}

func TestCommentCode(t *testing.T) {
	for _, lang := range []string{"C", "c"} {
		src := fence + lang + "\r\nint *p = 12; /* int\nreturn */\n\"https://a.com\" // <script>\n" + fence + "\n**after**"
		html := string(body(src))
		for _, want := range []string{
			`<span class="c-keyword">int</span> *p`,
			`<span class="c-number">12</span>`,
			"<span class=\"c-comment\">/* int\nreturn */</span>",
			`<span class="c-string">&#34;https://a.com&#34;</span>`,
			`<span class="c-comment">// &lt;script&gt;</span>`,
			"</code></pre><strong>after</strong>",
		} {
			if !strings.Contains(html, want) {
				t.Errorf("missing %q in %s", want, html)
			}
		}
	}
	html := string(body(fence + "C\n" + strings.Repeat("int ", 500) + "\n" + fence + "\n" + strings.Repeat("https://a.com/*x* ", 25)))
	if strings.Count(html, "<span") != 128 || strings.Count(html, "<a ") != 16 || strings.Contains(html, "<em>") || strings.Count(html, "int") != 500 {
		t.Fatal("lost literal text or exceeded formatting limits")
	}
}

// An untrusted string must never manufacture a tag or an attribute.
func FuzzCommentMarkup(f *testing.F) {
	for _, s := range []string{"*<script>**", fence + "c\n/*</code>*/\n" + fence,
		"`\\` *x", fence + "\" onclick=\"alert(1)\n<script>", "> https://example.org/a?b=1&c=2"} {
		f.Add(s)
	}
	safe := regexp.MustCompile(`</?(?:q|pre|code|strong|em)>|</(?:a|span)>|<span class="c-(?:keyword|number|comment|string)">|<a rel="ugc nofollow noreferrer" href="https?://[^"<>]+">`)
	f.Fuzz(func(t *testing.T, s string) {
		html := string(body(s))
		if strings.ContainsAny(safe.ReplaceAllString(html, ""), "<>") {
			t.Errorf("unexpected markup in %q", html)
		}
	})
}
