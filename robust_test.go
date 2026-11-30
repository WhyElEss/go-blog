package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// serve returns only after the request in progress has been answered, the
// timer has stopped and an announcement in progress has finished.
func TestServeWaitsForWorkInProgress(t *testing.T) {
	a := testApp(t)
	started, release := make(chan struct{}), make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		io.WriteString(w, "done")
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- a.serve(ctx, &http.Server{Handler: mux}, ln, 5*time.Second) }()

	got := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/slow")
		if err != nil {
			got <- "error: " + err.Error()
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		got <- string(b)
	}()
	<-started
	a.sendMu.Lock() // an announcement is going out
	cancel()
	select {
	case <-served:
		t.Fatal("serve returned while a request was still running")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if b := <-got; b != "done" {
		t.Fatalf("the request in progress got %q", b)
	}
	select {
	case <-served:
		t.Fatal("serve returned while an announcement was going out")
	case <-time.After(200 * time.Millisecond):
	}
	a.sendMu.Unlock()
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return")
	}
}

// A failure that may pass is tried again by the timer on a schedule; a
// post Bluesky made without the blog hearing back is found, not sent again.
func TestBlueskyRetries(t *testing.T) {
	a := testApp(t)
	fake := newFakeBluesky(t)
	a.bsky = newBluesky(Config{BlueskyHandle: "blog.example.com", BlueskyPassword: "app-pass", BlueskyService: fake.srv.URL})
	ck := adminCookieFor(a)
	post := func(path string, v url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(v.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(ck)
		return do(t, a, req)
	}
	get := func(slug string) Post {
		var p Post
		a.store.view(func(d *Data) { p = *d.postBySlug(slug) })
		return p
	}
	start := time.Now()
	a.now = func() time.Time { return start }
	defer func() { a.now = time.Now }()
	ctx := context.Background()

	// Bluesky is down: the failure is recorded with the next try.
	fake.down = true
	post("/admin/posts", url.Values{"title_en": {"Outage"}, "body_en": {"x"}, "bluesky": {"1"}, "action": {"publish"}})
	p := get("outage")
	if p.Bluesky != nil || !strings.Contains(p.BlueskyError, "502") || p.BlueskyTries != 1 || !p.BlueskyRetryAt.Equal(start.Add(blueskyRetries[0])) {
		t.Fatalf("after the outage: %q tries %d at %v", p.BlueskyError, p.BlueskyTries, p.BlueskyRetryAt)
	}
	// The editor says when the next try is.
	req := httptest.NewRequest("GET", "/admin/posts/"+p.ID, nil)
	req.AddCookie(ck)
	if b := do(t, a, req).Body.String(); !strings.Contains(b, "The next try is automatic") {
		t.Error("the editor does not show the next try")
	}
	// Not before its time.
	a.sendDue(ctx)
	if fake.sessions != 1 {
		t.Fatalf("tried early: %d sign-ins", fake.sessions)
	}
	// Each failed try waits longer; the tries run out.
	at := start
	for i := 1; i < len(blueskyRetries); i++ {
		at = get("outage").BlueskyRetryAt
		a.now = func() time.Time { return at }
		a.sendDue(ctx)
		if q := get("outage"); q.BlueskyTries != i+1 || !q.BlueskyRetryAt.Equal(at.Add(blueskyRetries[i])) {
			t.Fatalf("try %d: tries %d, next %v", i, q.BlueskyTries, q.BlueskyRetryAt)
		}
	}
	at = get("outage").BlueskyRetryAt
	a.now = func() time.Time { return at }
	a.sendDue(ctx)
	if q := get("outage"); !q.BlueskyRetryAt.IsZero() || q.BlueskyError == "" {
		t.Fatalf("after the last try: next %v, error %q", q.BlueskyRetryAt, q.BlueskyError)
	}
	n := fake.sessions
	a.now = func() time.Time { return at.Add(24 * time.Hour) }
	a.sendDue(ctx)
	if fake.sessions != n || n != len(blueskyRetries)+1 {
		t.Fatalf("sign-ins %d then %d, want %d and no more", n, fake.sessions, len(blueskyRetries)+1)
	}

	// Saving with the box ticked starts over, and it goes out.
	fake.down = false
	a.now = func() time.Time { return at.Add(25 * time.Hour) }
	// A cookie valid at the clock's new time.
	ck = &http.Cookie{Name: adminCookie, Value: a.signSession(at.Add(26 * time.Hour))}
	post("/admin/posts/"+p.ID, url.Values{"title_en": {"Outage"}, "body_en": {"x"}, "slug": {"outage"}, "bluesky": {"1"}})
	if q := get("outage"); q.Bluesky == nil || q.BlueskyError != "" || q.BlueskyTries != 0 || !q.BlueskyRetryAt.IsZero() || len(fake.records) != 1 {
		t.Fatalf("after the save: %+v %q %d records", q.Bluesky, q.BlueskyError, len(fake.records))
	}

	// The post is made but the answer is lost: the next try finds it.
	fake.lose = true
	post("/admin/posts", url.Values{"title_en": {"Lost"}, "body_en": {"x"}, "bluesky": {"1"}, "action": {"publish"}})
	q := get("lost")
	if q.Bluesky != nil || len(fake.records) != 2 || q.BlueskyRetryAt.IsZero() {
		t.Fatalf("lost answer: %+v, %d records, next %v", q.Bluesky, len(fake.records), q.BlueskyRetryAt)
	}
	at = q.BlueskyRetryAt
	a.now = func() time.Time { return at }
	a.sendDue(ctx)
	q = get("lost")
	if len(fake.records) != 2 {
		t.Fatalf("sent a second time: %d records", len(fake.records))
	}
	if q.Bluesky == nil || q.Bluesky.URI != "at://did:plc:test/app.bsky.feed.post/3r1" || q.Bluesky.URL != "https://bsky.app/profile/did:plc:test/post/3r1" || q.BlueskyError != "" {
		t.Fatalf("found post not recorded: %+v %q", q.Bluesky, q.BlueskyError)
	}
}

func TestTransient(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{&xrpcError{Status: 502}, true},
		{&xrpcError{Status: 429}, true},
		{&xrpcError{Status: 401, Code: "AuthenticationRequired"}, false},
		{&xrpcError{Status: 400, Code: "InvalidRequest"}, false},
		{context.DeadlineExceeded, true},
		{errBlueskyOff, false},
	} {
		if got := transient(c.err); got != c.want {
			t.Errorf("transient(%v) = %v", c.err, got)
		}
	}
}

// A save that cannot be written leaves the data as it was.
func TestStoreUpdateRollsBack(t *testing.T) {
	a := testApp(t)
	if err := a.store.update(func(d *Data) error {
		d.Posts = append(d.Posts, &Post{ID: "a", Slug: "kept", Title: "Kept"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	good := a.store.path
	a.store.path = filepath.Join(t.TempDir(), "missing", "blog.json")
	err := a.store.update(func(d *Data) error {
		d.Posts[0].Title = "Changed"
		d.Posts = append(d.Posts, &Post{ID: "b", Slug: "lost"})
		d.Settings.Title = "Changed"
		return nil
	})
	if err == nil {
		t.Fatal("the save did not fail")
	}
	a.store.view(func(d *Data) {
		if len(d.Posts) != 1 || d.Posts[0].Title != "Kept" || d.Settings.Title == "Changed" || d.Images == nil {
			t.Errorf("not rolled back: %d posts, %q, %q", len(d.Posts), d.Posts[0].Title, d.Settings.Title)
		}
	})
	// fn's own error rolls back too.
	a.store.path = good
	a.store.update(func(d *Data) error {
		d.Posts[0].Title = "Half"
		return errNotFound
	})
	a.store.view(func(d *Data) {
		if d.Posts[0].Title != "Kept" {
			t.Errorf("fn error not rolled back: %q", d.Posts[0].Title)
		}
	})
}

// A live post's old address follows a change of its slug.
func TestSlugChangeRedirects(t *testing.T) {
	a := testApp(t)
	ck := adminCookieFor(a)
	post := func(path string, v url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(v.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(ck)
		return do(t, a, req)
	}
	loc := func(path string) (int, string) {
		rec := do(t, a, httptest.NewRequest("GET", path, nil))
		return rec.Code, rec.Header().Get("Location")
	}
	post("/admin/posts", url.Values{"title_en": {"First"}, "slug": {"first"}, "body_en": {"x"}, "action": {"publish"}})
	var id string
	a.store.view(func(d *Data) { id = d.postBySlug("first").ID })
	edit := func(slug string) {
		post("/admin/posts/"+id, url.Values{"title_en": {"First"}, "slug": {slug}, "body_en": {"x"}})
	}
	edit("second")
	if c, l := loc("/first/"); c != http.StatusMovedPermanently || l != "/second/" {
		t.Fatalf("/first/: %d %s", c, l)
	}
	if c, _ := loc("/second/"); c != http.StatusOK {
		t.Fatalf("/second/: %d", c)
	}
	// A chain collapses; going back to an old slug serves the post there.
	edit("third")
	if _, l := loc("/first/"); l != "/third/" {
		t.Errorf("/first/ after the second change: %s", l)
	}
	edit("first")
	if c, _ := loc("/first/"); c != http.StatusOK {
		t.Errorf("/first/ is the post again: %d", c)
	}
	if _, l := loc("/third/"); l != "/first/" {
		t.Errorf("/third/: %s", l)
	}
	// A draft's slug was never out: no redirect.
	post("/admin/posts", url.Values{"title_en": {"Draft"}, "slug": {"draft-a"}, "body_en": {"x"}})
	var did string
	a.store.view(func(d *Data) { did = d.postBySlug("draft-a").ID })
	post("/admin/posts/"+did, url.Values{"title_en": {"Draft"}, "slug": {"draft-b"}, "body_en": {"x"}})
	a.store.view(func(d *Data) {
		if _, ok := d.SlugRedirects["draft-a"]; ok {
			t.Error("a draft's old slug redirects")
		}
	})
}

// og:url names the same address as the canonical link.
func TestOGURLIsCanonical(t *testing.T) {
	a := testApp(t)
	a.store.update(func(d *Data) error {
		d.Posts = append(d.Posts, &Post{ID: "a", Slug: "both", Title: "Both", Body: "x", PublishedAt: time.Now().Add(-time.Hour),
			Translation: &Translation{Title: "Оба", Body: "y"}})
		return nil
	})
	for path, want := range map[string]string{
		"/both/?lang=ru": "https://blog.example.com/both/?lang=ru",
		"/both/":         "https://blog.example.com/both/",
		"/?lang=en":      "https://blog.example.com/?lang=en",
		"/nothing/":      "https://blog.example.com/nothing/",
	} {
		b := do(t, a, httptest.NewRequest("GET", path, nil)).Body.String()
		if !strings.Contains(b, `<meta property="og:url" content="`+want+`">`) {
			t.Errorf("%s: og:url is not %s", path, want)
		}
	}
}

// Picture links have a name; YouTube players load when scrolled to.
func TestZoomLinkNamesAndLazyPlayers(t *testing.T) {
	md := newMarkdown(func(key string) (Image, bool) {
		return Image{Key: key, Width: 1440, Height: 960, Widths: []int{600, 1000, 1440}}, true
	}, "")
	for _, c := range []struct{ lang, src, want string }{
		{"en", "![](/img/a.jpg)", `aria-label="Open image"`},
		{"ru", "![](/img/a.jpg)", `aria-label="Открыть картинку"`},
		{"en", `![](/img/a.jpg "Lake")`, `aria-label="Lake"`},
		{"en", "[gallery]\n![](/img/a.jpg)\n![](/img/b.jpg \"Stairs\")", `aria-label="Stairs"`},
	} {
		h, err := md.renderIn(c.src, c.lang)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(h, c.want) {
			t.Errorf("%s %q: no %s in\n%s", c.lang, c.src, c.want, h)
		}
	}
	// A picture with alt text is named by it; no label then.
	if h, _ := md.renderIn("![A turntable](/img/a.jpg)", "en"); strings.Contains(h, "aria-label") {
		t.Errorf("alt text and a label: %s", h)
	}
	if h, _ := md.renderIn("![](/img/a.jpg \"Under it\")\n", "en"); !strings.Contains(h, `aria-label="Under it"`) {
		t.Errorf("figure caption not the name: %s", h)
	}
	if h, _ := md.render("https://www.youtube.com/watch?v=gYc5zrXC52k\n"); !strings.Contains(h, `loading="lazy"`) {
		t.Errorf("YouTube player not lazy: %s", h)
	}

	// The cover link on a post page too, in the post's language.
	a := testApp(t)
	im, err := a.addImage("c.jpg", false, encodeJPEG(t, 1200, 630, 0), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	a.store.update(func(d *Data) error {
		d.Posts = append(d.Posts, &Post{ID: "a", Slug: "ru-post", Title: "Пост", Lang: "ru", Body: "x", Cover: "/img/" + im.Key, PublishedAt: time.Now().Add(-time.Hour)})
		return nil
	})
	if b := do(t, a, httptest.NewRequest("GET", "/ru-post/", nil)).Body.String(); !strings.Contains(b, `aria-label="Открыть картинку"`) {
		t.Error("cover link has no name")
	}
}

func TestPagerOneAddressPerPage(t *testing.T) {
	a := testApp(t)
	a.store.update(func(d *Data) error {
		d.Settings.PostsPerPage = 1
		for _, s := range []string{"a", "b", "c"} {
			d.Posts = append(d.Posts, &Post{ID: s, Slug: s, Title: s, Body: "x", Tags: []string{"T"}, PublishedAt: time.Now().Add(-time.Hour)})
		}
		return nil
	})
	for path, want := range map[string]int{"/page/2/": 200, "/page/02/": 404, "/page/+2/": 404, "/tag/t/page/2/": 200, "/tag/t/page/002/": 404} {
		if c := do(t, a, httptest.NewRequest("GET", path, nil)).Code; c != want {
			t.Errorf("%s: %d, want %d", path, c, want)
		}
	}
}

// Status messages are read out; the editor's tabs and tag list follow the
// WAI-ARIA patterns.
func TestAccessibleMarkup(t *testing.T) {
	a := testApp(t)
	a.store.update(func(d *Data) error {
		d.Posts = append(d.Posts, &Post{ID: "a", Slug: "p", Title: "P", Body: "x", Tags: []string{"Vinyl", "Canada"}, PublishedAt: time.Now().Add(-time.Hour)})
		return nil
	})
	if b := do(t, a, httptest.NewRequest("GET", "/p/", nil)).Body.String(); !strings.Contains(b, `<span class="share-status" role="status"></span>`) {
		t.Error("share box has no status region")
	}
	ck := adminCookieFor(a)
	for _, path := range []string{"/admin/posts/a", "/admin/images", "/admin/settings"} {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(ck)
		b := do(t, a, req).Body.String()
		if !strings.Contains(b, `id="upload-status" role="status"`) {
			t.Errorf("%s: upload status is not a status region", path)
		}
		if path != "/admin/posts/a" {
			continue
		}
		for _, want := range []string{
			`role="tablist" aria-label="Text language"`,
			`role="tab" id="tab-en" data-tab="en" aria-controls="title-en body-en excerpt-en" aria-selected="true" tabindex="0"`,
			`role="tab" id="tab-ru" data-tab="ru" aria-controls="title-ru body-ru excerpt-ru" aria-selected="false" tabindex="-1"`,
			`id="title-ru"`, `id="body-en"`, `id="excerpt-ru"`,
			`role="combobox" aria-autocomplete="list"`,
			`<li role="option" id="tag-opt-0" aria-selected="false" data-tag="Canada">`,
			`<li role="option" id="tag-opt-1" aria-selected="false" data-tag="Vinyl">`,
		} {
			if !strings.Contains(b, want) {
				t.Errorf("editor lacks %s", want)
			}
		}
	}
}

// Without BASE_URL only a plain host name from the request goes into
// links; /lang/ is out of the crawl.
func TestOriginHostAndLangLinks(t *testing.T) {
	a := testApp(t)
	a.cfg.BaseURL = ""
	robots := func(host string) string {
		req := httptest.NewRequest("GET", "/robots.txt", nil)
		req.Host = host
		return do(t, a, req).Body.String()
	}
	for host, want := range map[string]string{
		"blog.example.org":      "http://blog.example.org/sitemap.xml",
		"Blog.Example.org:8096": "http://blog.example.org:8096/sitemap.xml",
		"192.168.2.110:2368":    "http://192.168.2.110:2368/sitemap.xml",
		"[::1]:8096":            "http://[::1]:8096/sitemap.xml",
		"evil.example/x?":       "http://localhost/sitemap.xml",
		`a"b`:                   "http://localhost/sitemap.xml",
	} {
		if b := robots(host); !strings.Contains(b, "Sitemap: "+want+"\n") {
			t.Errorf("Host %q: %q", host, b)
		}
	}
	if b := robots("blog.example.org"); !strings.Contains(b, "Disallow: /lang/\n") {
		t.Errorf("robots.txt lets /lang/ be crawled: %q", b)
	}
	if b := do(t, a, httptest.NewRequest("GET", "/", nil)).Body.String(); !strings.Contains(b, `href="/lang/ru?next=%2f" rel="nofollow"`) {
		t.Error("language link is followed")
	}
}
