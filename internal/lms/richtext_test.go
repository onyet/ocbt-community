package lms

import (
	"strings"
	"testing"
)

func TestRenderBody(t *testing.T) {
	cases := []struct {
		name, in string
		want     []string
		banned   []string
	}{
		{"plain text keeps breaks", "Baris satu\n5 < 6 & 7", []string{"<p>Baris satu<br>5 &lt; 6 &amp; 7</p>"}, nil},
		{"formatting kept", "<p>Halo <strong>dunia</strong></p><ul><li>a</li></ul>", []string{"<strong>dunia</strong>", "<li>a</li>"}, nil},
		{"script and handlers dropped", `<p onclick="x()">a</p><script>alert(1)</script>`, []string{"<p>a</p>"}, []string{"script", "onclick", "alert"}},
		{"images dropped", `<p>a<img src="http://x/y.png" onerror="z()"></p>`, []string{"<p>a</p>"}, []string{"img", "onerror"}},
		{"javascript links dropped", `<a href="javascript:alert(1)">klik</a>`, []string{"klik"}, []string{"javascript"}},
		{"safe link kept with rel", `<a href="https://contoh.id">situs</a>`, []string{`href="https://contoh.id"`, "nofollow"}, nil},
		{"empty", "   ", []string{""}, nil},
	}
	for _, c := range cases {
		got := RenderBody(c.in)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q does not contain %q", c.name, got, w)
			}
		}
		for _, b := range c.banned {
			if strings.Contains(strings.ToLower(got), b) {
				t.Errorf("%s: %q must not contain %q", c.name, got, b)
			}
		}
	}
	if again := RenderBody(RenderBody("a\nb")); again != RenderBody("a\nb") {
		t.Errorf("RenderBody is not idempotent: %q", again)
	}
	if _, err := prepareBody(strings.Repeat("<p>x</p>", 20000)); err == nil {
		t.Error("oversized body accepted")
	}
}
