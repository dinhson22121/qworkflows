package web

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"
)

var (
	unsafeScriptTokens = []string{
		"innerHTML",
		"outerHTML",
		"insertAdjacentHTML",
		"document.write",
		"eval(",
		"new Function(",
		"http://",
		"https://",
	}
	styleAttributeCall   = regexp.MustCompile(`setAttribute\(\s*['"]style['"]`)
	inlineStyleAttribute = regexp.MustCompile(`(?i)\sstyle\s*=`)
	inlineStyleElement   = regexp.MustCompile(`(?i)<style\b`)
	scriptTag            = regexp.MustCompile(`(?i)<script\b[^>]*>`)
	scriptSrcAttribute   = regexp.MustCompile(`(?i)\ssrc\s*=`)
)

func TestStaticScriptsAvoidUnsafeDOMAndEvalAPIs(t *testing.T) {
	for name, src := range readAssets(t, "assets/static", ".js") {
		for _, token := range unsafeScriptTokens {
			if strings.Contains(src, token) {
				t.Errorf("%s contains forbidden token %q", name, token)
			}
		}
	}
}

func TestStaticAssetsHaveNoInlineStyleStrings(t *testing.T) {
	for name, src := range readAssets(t, "assets/static", ".js", ".css") {
		if strings.Contains(src, "style=") {
			t.Errorf("%s contains a style= attribute string", name)
		}
	}
}

func TestStaticScriptsDoNotSetStyleAttribute(t *testing.T) {
	for name, src := range readAssets(t, "assets/static", ".js") {
		if styleAttributeCall.MatchString(src) {
			t.Errorf("%s sets a style attribute via setAttribute", name)
		}
	}
}

func TestTemplatesHaveNoInlineStyleOrScriptBlocks(t *testing.T) {
	for name, src := range readAssets(t, "assets/templates", ".html") {
		if inlineStyleAttribute.MatchString(src) {
			t.Errorf("%s contains an inline style attribute", name)
		}
		if inlineStyleElement.MatchString(src) {
			t.Errorf("%s contains an inline <style> block", name)
		}
		for _, tag := range scriptTag.FindAllString(src, -1) {
			if !scriptSrcAttribute.MatchString(tag) {
				t.Errorf("%s contains an inline script tag %q", name, tag)
			}
		}
	}
}

func readAssets(t *testing.T, root string, exts ...string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := fs.WalkDir(assets, root, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !hasExtension(name, exts) {
			return nil
		}
		content, readErr := fs.ReadFile(assets, name)
		if readErr != nil {
			return readErr
		}
		files[name] = string(content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no %v files found under %s", exts, root)
	}
	return files
}

func hasExtension(name string, exts []string) bool {
	for _, ext := range exts {
		if path.Ext(name) == ext {
			return true
		}
	}
	return false
}
