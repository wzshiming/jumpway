package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestStaticsIndex(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/", "", http.StatusOK)
	if mediaType := mediaTypeOf(t, response); mediaType != "text/html" {
		t.Fatalf("GET /: Content-Type = %q, want text/html", response.Header().Get("Content-Type"))
	}
	document, err := html.Parse(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	attr := func(node *html.Node, key string) string {
		for _, attribute := range node.Attr {
			if attribute.Key == key {
				return attribute.Val
			}
		}
		return ""
	}
	javascript := []string{"text/javascript", "application/javascript"}
	stylesheet := []string{"text/css"}
	type asset struct {
		kind       string
		reference  string
		mediaTypes []string
	}
	var assets []asset
	counts := map[string]int{}
	for node := range document.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		switch node.Data {
		case "script":
			if src := attr(node, "src"); src != "" {
				assets = append(assets, asset{kind: "script", reference: src, mediaTypes: javascript})
			}
		case "link":
			href := attr(node, "href")
			switch attr(node, "rel") {
			case "stylesheet":
				assets = append(assets, asset{kind: "stylesheet", reference: href, mediaTypes: stylesheet})
			case "modulepreload":
				assets = append(assets, asset{kind: "script", reference: href, mediaTypes: javascript})
			case "icon":
				assets = append(assets, asset{kind: "icon", reference: href, mediaTypes: []string{"image/"}})
			}
		case "img":
			assets = append(assets, asset{kind: "image", reference: attr(node, "src"), mediaTypes: []string{"image/"}})
		}
	}
	base := &url.URL{Path: "/"}
	for _, candidate := range assets {
		counts[candidate.kind]++
		reference, err := url.Parse(candidate.reference)
		if err != nil {
			t.Errorf("%s %q: %v", candidate.kind, candidate.reference, err)
			continue
		}
		if reference.Scheme != "" || reference.Host != "" {
			t.Errorf("%s %q is not served from this origin", candidate.kind, candidate.reference)
			continue
		}
		target := base.ResolveReference(reference).EscapedPath()
		response := requestAPI(t, handler, http.MethodGet, target, "", http.StatusOK)
		mediaType := mediaTypeOf(t, response)
		if !slices.ContainsFunc(candidate.mediaTypes, func(want string) bool { return strings.HasPrefix(mediaType, want) }) {
			t.Errorf("%s %s: Content-Type = %q, want one of %q", candidate.kind, target, response.Header().Get("Content-Type"), candidate.mediaTypes)
		}
		if response.Body.Len() == 0 {
			t.Errorf("%s %s: empty body", candidate.kind, target)
		}
	}
	if counts["script"] == 0 || counts["stylesheet"] == 0 || counts["icon"] == 0 {
		t.Fatalf("index.html references %d scripts, %d stylesheets and %d icons, want at least one of each", counts["script"], counts["stylesheet"], counts["icon"])
	}
	requestAPI(t, handler, http.MethodGet, "/does-not-exist.js", "", http.StatusNotFound)
	requestAPI(t, handler, http.MethodGet, "/assets/does-not-exist.js", "", http.StatusNotFound)
}

func indexScript(t *testing.T, handler http.Handler) string {
	t.Helper()
	response := requestAPI(t, handler, http.MethodGet, "/", "", http.StatusOK)
	document, err := html.Parse(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	for node := range document.Descendants() {
		if node.Type != html.ElementNode || node.Data != "script" {
			continue
		}
		for _, attribute := range node.Attr {
			if attribute.Key == "src" && strings.HasPrefix(attribute.Val, "/assets/") {
				return attribute.Val
			}
		}
	}
	t.Fatal("index.html references no /assets/ script")
	return ""
}

func TestStaticsAssetCompression(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	target := indexScript(t, handler)
	plain := requestAPI(t, handler, http.MethodGet, target, "", http.StatusOK)
	compressed := requestEncoded(t, handler, http.MethodGet, target, "", "gzip", http.StatusOK)
	if encoding := plain.Header().Values("Content-Encoding"); len(encoding) != 0 {
		t.Fatalf("plain Content-Encoding = %q, want none", encoding)
	}
	if mediaType := mediaTypeOf(t, plain); mediaType != "text/javascript" && mediaType != "application/javascript" {
		t.Fatalf("Content-Type = %q, want JavaScript", plain.Header().Get("Content-Type"))
	}
	if got, want := compressed.Header().Get("Content-Type"), plain.Header().Get("Content-Type"); got != want {
		t.Fatalf("gzip Content-Type = %q, want %q", got, want)
	}
	const immutable = "public, max-age=31536000, immutable"
	for name, response := range map[string]*httptest.ResponseRecorder{"plain": plain, "gzip": compressed} {
		if got := response.Header().Get("Cache-Control"); got != immutable {
			t.Errorf("%s Cache-Control = %q, want %q", name, got, immutable)
		}
	}
	if vary := strings.Join(compressed.Header().Values("Vary"), ","); !strings.Contains(vary, "Accept-Encoding") {
		t.Errorf("Vary = %q, want Accept-Encoding", vary)
	}
	if compressed.Body.Len() >= plain.Body.Len() {
		t.Errorf("gzip body = %d bytes, want fewer than %d", compressed.Body.Len(), plain.Body.Len())
	}
	if body := gunzip(t, compressed); !bytes.Equal(body, plain.Body.Bytes()) {
		t.Fatalf("gunzipped body = %d bytes, want the %d plain bytes", len(body), plain.Body.Len())
	}
}

func TestStaticsCacheControl(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	for _, test := range []struct {
		target string
		status int
		body   string
	}{
		{target: "/", status: http.StatusOK},
		{target: "/missing.js", status: http.StatusNotFound, body: "404 page not found\n"},
		{target: "/assets/missing.js", status: http.StatusNotFound, body: "404 page not found\n"},
	} {
		t.Run(test.target, func(t *testing.T) {
			plain := requestAPI(t, handler, http.MethodGet, test.target, "", test.status)
			compressed := requestEncoded(t, handler, http.MethodGet, test.target, "", "gzip", test.status)
			for name, response := range map[string]*httptest.ResponseRecorder{"plain": plain, "gzip": compressed} {
				if got := response.Header().Get("Cache-Control"); got != "no-cache" {
					t.Errorf("%s Cache-Control = %q, want no-cache", name, got)
				}
			}
			if encoding := plain.Header().Values("Content-Encoding"); len(encoding) != 0 {
				t.Fatalf("plain Content-Encoding = %q, want none", encoding)
			}
			if body := gunzip(t, compressed); !bytes.Equal(body, plain.Body.Bytes()) {
				t.Fatalf("gunzipped body = %q, want %q", body, plain.Body.Bytes())
			}
			if test.body != "" && plain.Body.String() != test.body {
				t.Fatalf("body = %q, want %q", plain.Body.String(), test.body)
			}
		})
	}
}

// FileServer answers an unsatisfiable Range through its error path, which drops the headers set before it ran.
func TestStaticsRangeError(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	target := indexScript(t, handler)
	for _, target := range []string{target, "/"} {
		t.Run(target, func(t *testing.T) {
			responses := map[string]*httptest.ResponseRecorder{}
			for _, encoding := range []string{"", "gzip"} {
				request := httptest.NewRequest(http.MethodGet, target, nil)
				request.Header.Set("Range", "bytes=999999999-")
				if encoding != "" {
					request.Header.Set("Accept-Encoding", encoding)
				}
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				if response.Code != http.StatusRequestedRangeNotSatisfiable {
					t.Fatalf("Accept-Encoding %q: status = %d, want 416", encoding, response.Code)
				}
				if got := response.Header().Get("Cache-Control"); got != "no-cache" {
					t.Errorf("Accept-Encoding %q: Cache-Control = %q, want no-cache", encoding, got)
				}
				responses[encoding] = response
			}
			if encoding := responses[""].Header().Values("Content-Encoding"); len(encoding) != 0 {
				t.Fatalf("plain Content-Encoding = %q, want none", encoding)
			}
			if body := gunzip(t, responses["gzip"]); !bytes.Equal(body, responses[""].Body.Bytes()) {
				t.Fatalf("gunzipped body = %q, want %q", body, responses[""].Body.Bytes())
			}
		})
	}
}

func TestWebUICompression(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestEncoded(t, handler, http.MethodPut, "/apis/configs/web-ui", `{"host":"127.0.0.1","port":70000}`, "gzip", http.StatusBadRequest)
	if mediaType := mediaTypeOf(t, response); mediaType != "text/plain" {
		t.Fatalf("Content-Type = %q, want text/plain", response.Header().Get("Content-Type"))
	}
	if body := gunzip(t, response); !strings.Contains(string(body), "web_ui.port") {
		t.Fatalf("body = %q, want invalid web_ui.port error", body)
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0", fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)
	response = requestEncoded(t, handler, http.MethodPut, "/apis/configs/web-ui", `{"host":"localhost","port":1098}`, "gzip", http.StatusOK)
	if body := gunzip(t, response); strings.TrimSpace(string(body)) != "null" {
		t.Fatalf("body = %q, want null", body)
	}
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.WebUI.Host != "localhost" || conf.WebUI.Port != 1098 {
		t.Fatalf("saved web_ui = %#v, want localhost:1098", conf.WebUI)
	}
}
