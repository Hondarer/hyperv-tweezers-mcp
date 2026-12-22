package doclinks

import (
	"reflect"
	"testing"
)

func TestSlug(t *testing.T) {
	for _, c := range []struct{ heading, want string }{
		{"SSH の経路の確認", "ssh-の経路の確認"},
		{"ツールの選択 (--tools)", "ツールの選択---tools"},
		{"Remote - SSH 自身による取得", "remote---ssh-自身による取得"},
		{"code-server の拡張・エージェント ホストへの適用", "code-server-の拡張エージェント-ホストへの適用"},
		{"手元との転送 (bridge)", "手元との転送-bridge"},
		{"L1: job_read の画面の状態", "l1-job_read-の画面の状態"},
		{"Q-013 docs/prompts past の行き先のないリンクの扱い", "q-013-docsprompts-past-の行き先のないリンクの扱い"},
		{"全角　空白", "全角空白"},
		{"手順①と「括弧」（全角）：。", "手順と括弧全角"},
		{"絵文字 ✅ 完了", "絵文字--完了"},
		{"`code` と *強調*", "code-と-強調"},
		{"ユーザー", "ユーザー"},
	} {
		if got := Slug(c.heading); got != c.want {
			t.Errorf("Slug(%q) = %q, want %q", c.heading, got, c.want)
		}
	}
}

func TestParseAnchors(t *testing.T) {
	d := parse("# 経緯\n\n## 経緯\n\n### 経緯 ###\n\n## 経緯-1\n\n#nothashtag\n")
	for _, a := range []string{"経緯", "経緯-1", "経緯-2", "経緯-1-1"} {
		if !d.anchors[a] {
			t.Errorf("anchor %q missing; have %v", a, d.anchors)
		}
	}
	if d.anchors["nothashtag"] {
		t.Error("#nothashtag is not a heading")
	}
}

func targets(d doc) []string {
	var out []string
	for _, l := range d.links {
		out = append(out, l.target)
	}
	return out
}

func TestParseLinks(t *testing.T) {
	src := "---\nname: x\nlink: [a](front.md)\n---\n" +
		"<!--\n[b](comment.md)\n-->\n" +
		"text <!-- [c](inline-comment.md) --> [d](d.md)\n" +
		"`[e](span.md)` and ``[f](`g`.md)`` then [h](h.md \"title\")\n" +
		"```\n[i](fence.md)\n# not a heading\n```\n" +
		"  ~~~{.bash caption=\"x\"}\n[j](tilde.md)\n  ~~~\n" +
		"1. step\n\n    ```text\n    [k](indented-fence.md)\n    ```\n" +
		"[outer [nested] text](nested.md) ![alt](img.png) [ext](https://example.com) [anc](#here)\n" +
		"[angle](<with space.md>) [code `x`](code.md)\n"
	d := parse(src)
	want := []string{"d.md", "h.md", "nested.md", "img.png", "https://example.com", "#here", "with space.md", "code.md"}
	if got := targets(d); !reflect.DeepEqual(got, want) {
		t.Errorf("targets = %q, want %q", got, want)
	}
	if d.anchors["not-a-heading"] {
		t.Error("a line in a fence is not a heading")
	}
	if len(d.problems) != 0 {
		t.Errorf("problems = %v", d.problems)
	}
	if d.links[len(d.links)-1].text != "code `x`" {
		t.Errorf("link text = %q", d.links[len(d.links)-1].text)
	}
}

func TestParseProblems(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"text\n```go\nfunc x() {}\n", "unclosed code fence"},
		{"[ref]: https://example.com\n", "unsupported link syntax"},
		{"see <a href=\"x.md\">x</a>\n", "unsupported link syntax"},
		{"## [link](x.md) heading\n", "unsupported heading markup"},
	} {
		d := parse(c.src)
		if len(d.problems) != 1 || d.problems[0].msg != c.want {
			t.Errorf("parse(%q) problems = %v, want %q", c.src, d.problems, c.want)
		}
	}
}
