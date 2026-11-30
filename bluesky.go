package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// blueskyText goes above the link card. Crossposter, which copies the
// account's posts to X and Mastodon, appends the card's URL to it there.
const blueskyText = "New blog post"

// blueskyThumbMax is the largest preview image the external embed takes
// (app.bsky.embed.external, thumb maxSize).
const blueskyThumbMax = 1_000_000

// Syndication records a post sent to another site.
type Syndication struct {
	URL    string    `json:"url,omitempty"` // the post there, for people
	URI    string    `json:"uri,omitempty"` // its at:// record
	SentAt time.Time `json:"sent_at"`
}

// bluesky posts links to new blog posts with an app password.
type bluesky struct {
	service, handle, password string
	client                    *http.Client
}

func newBluesky(cfg Config) *bluesky {
	if cfg.BlueskyHandle == "" || cfg.BlueskyPassword == "" {
		return nil
	}
	return &bluesky{
		service: strings.TrimRight(cfg.BlueskyService, "/"), handle: cfg.BlueskyHandle, password: cfg.BlueskyPassword,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

// blueskyCard is what the link card shows.
type blueskyCard struct {
	URL, Title, Description, Lang string
	Thumb                         []byte // JPEG/PNG/GIF/WebP, or nil
	ThumbType                     string
}

// xrpcError is an error answer from the server: {"error": "...", "message": "..."}.
type xrpcError struct {
	Status        int
	Code, Message string
}

func (e *xrpcError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s: %s (HTTP %d)", e.Code, e.Message, e.Status)
	}
	return fmt.Sprintf("%s (HTTP %d)", e.Code, e.Status)
}

// call sends one XRPC procedure (POST); body is JSON unless contentType
// is set.
func (b *bluesky) call(ctx context.Context, method, token string, body any, contentType string, out any) error {
	var rd io.Reader
	if raw, ok := body.([]byte); ok {
		rd = bytes.NewReader(raw)
	} else if body != nil {
		j, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd, contentType = bytes.NewReader(j), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.service+"/xrpc/"+method, rd)
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return b.send(req, method, token, out)
}

// query sends one XRPC query (GET).
func (b *bluesky) query(ctx context.Context, method, token string, params url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.service+"/xrpc/"+method+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	return b.send(req, method, token, out)
}

func (b *bluesky) send(req *http.Request, method, token string, out any) error {
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct{ Error, Message string }
		json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("%s: %w", method, &xrpcError{Status: resp.StatusCode, Code: e.Error, Message: e.Message})
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// blueskyLookback is how many of the account's newest posts are searched
// for one that already carries the card (findPost). The account is the
// author's own, with replies and other posts between the blog's.
const blueskyLookback = 100

// findPost returns the account's post whose link card points at uri, if
// it is among the newest blueskyLookback posts. A post can be out with
// the blog not knowing: Bluesky created it but the answer was lost, or the
// blog stopped before recording it. Looking first makes a retry safe.
func (b *bluesky) findPost(ctx context.Context, token, did, uri string) (*Syndication, error) {
	var list struct {
		Records []struct {
			URI   string `json:"uri"`
			Value struct {
				CreatedAt string `json:"createdAt"`
				Embed     struct {
					Type     string `json:"$type"`
					External struct {
						URI string `json:"uri"`
					} `json:"external"`
				} `json:"embed"`
			} `json:"value"`
		} `json:"records"`
	}
	params := url.Values{"repo": {did}, "collection": {"app.bsky.feed.post"}, "limit": {fmt.Sprint(blueskyLookback)}}
	if err := b.query(ctx, "com.atproto.repo.listRecords", token, params, &list); err != nil {
		return nil, err
	}
	for _, r := range list.Records {
		if r.Value.Embed.Type == "app.bsky.embed.external" && r.Value.Embed.External.URI == uri {
			s := syndication(did, r.URI)
			s.SentAt, _ = time.Parse(time.RFC3339, r.Value.CreatedAt)
			return &s, nil
		}
	}
	return nil, nil
}

// syndication names a post by its at:// URI and its bsky.app address.
func syndication(did, uri string) Syndication {
	s := Syndication{URI: uri}
	if i := strings.LastIndex(uri, "/"); i >= 0 {
		s.URL = "https://bsky.app/profile/" + did + "/post/" + uri[i+1:]
	}
	return s
}

// post signs in and creates a post with a link card. It answers with the
// post's at:// URI and its bsky.app URL.
func (b *bluesky) post(ctx context.Context, c blueskyCard, now time.Time) (Syndication, error) {
	var session struct{ AccessJwt, Did, Handle string }
	if err := b.call(ctx, "com.atproto.server.createSession", "", map[string]string{"identifier": b.handle, "password": b.password}, "", &session); err != nil {
		return Syndication{}, err
	}
	if s, err := b.findPost(ctx, session.AccessJwt, session.Did, c.URL); err != nil {
		return Syndication{}, err
	} else if s != nil {
		log.Printf("bluesky: %s is already on the account, %s", c.URL, s.URL)
		if s.SentAt.IsZero() {
			s.SentAt = now
		}
		return *s, nil
	}
	external := map[string]any{"uri": c.URL, "title": c.Title, "description": c.Description}
	if c.Thumb != nil {
		var up struct{ Blob json.RawMessage }
		if err := b.call(ctx, "com.atproto.repo.uploadBlob", session.AccessJwt, c.Thumb, c.ThumbType, &up); err != nil {
			// A card without its picture is still worth sending.
			log.Printf("bluesky: thumbnail not uploaded: %v", err)
		} else {
			external["thumb"] = up.Blob
		}
	}
	record := map[string]any{
		"$type":     "app.bsky.feed.post",
		"text":      blueskyText,
		"createdAt": now.UTC().Format(time.RFC3339),
		"langs":     []string{c.Lang},
		"embed":     map[string]any{"$type": "app.bsky.embed.external", "external": external},
	}
	var created struct{ URI, CID string }
	err := b.call(ctx, "com.atproto.repo.createRecord", session.AccessJwt,
		map[string]any{"repo": session.Did, "collection": "app.bsky.feed.post", "record": record}, "", &created)
	if err != nil {
		return Syndication{}, err
	}
	s := syndication(session.Did, created.URI)
	s.SentAt = now
	return s, nil
}

// blueskyCardFor builds the card for a post in its original language: the
// plain URL, which shows each reader the version in their own language.
func (a *App) blueskyCardFor(p Post) blueskyCard {
	v := p.text(p.Lang)
	c := blueskyCard{URL: a.cfg.BaseURL + postURL(&p), Title: v.Title, Description: a.textExcerpt(v), Lang: v.Lang}
	if c.URL == postURL(&p) {
		log.Printf("bluesky: BASE_URL is not set, the card links %s", c.URL)
	}
	c.Thumb, c.ThumbType = a.coverThumb(&p)
	return c
}

// coverThumb reads the largest copy of the post's cover (its cut copy,
// cards.go, when there is one) that the card takes. Covers from other
// sites and SVGs go without a picture.
func (a *App) coverThumb(p *Post) ([]byte, string) {
	im, _, ok := a.postCover(p)
	if !ok {
		return nil, ""
	}
	key := im.Key
	types := map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp"}
	ctype := types[strings.ToLower(path.Ext(key))]
	if ctype == "" {
		return nil, ""
	}
	// Widest first, but no wider than a card needs.
	for i := len(im.Widths) - 1; i >= 0; i-- {
		w := im.Widths[i]
		if w > maxImageSide {
			continue
		}
		file := strings.TrimPrefix(variantURL(im.Key, im.Width, w), "/img/")
		data, err := os.ReadFile(filepath.Join(a.imagesDir, filepath.FromSlash(file)))
		if err == nil && len(data) <= blueskyThumbMax {
			return data, ctype
		}
	}
	return nil, ""
}

var errBlueskyOff = errors.New("Bluesky is not set up")

// blueskyRetries are the waits before each automatic new try after a
// failure that may pass by itself: no network, a 5xx or a 429 from the
// server. Seven tries over about eight hours, each with one sign-in,
// far inside createSession's limit of 30 per 5 minutes and 300 a day per
// account (docs.bsky.app, "Rate Limits"). Other failures (a wrong app
// password, a rejected record) wait for the admin to save the post again.
var blueskyRetries = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour}

// transient reports whether a failed send is worth trying again.
func transient(err error) bool {
	var xe *xrpcError
	if errors.As(err, &xe) {
		return xe.Status >= 500 || xe.Status == http.StatusTooManyRequests
	}
	return !errors.Is(err, errBlueskyOff)
}

// blueskyDue reports whether the post's link should go out now: it asks
// for one, has none, is live, and has not failed, or failed in a way that
// is retried and its next try has come.
func (p *Post) blueskyDue(now time.Time) bool {
	if !p.SendBluesky || p.Bluesky != nil || !p.live(now) {
		return false
	}
	return p.BlueskyError == "" || (!p.BlueskyRetryAt.IsZero() && !now.Before(p.BlueskyRetryAt))
}

// sendBluesky posts the link once, if the post asks for it and visitors
// can see it. The result or the error is recorded on the post.
func (a *App) sendBluesky(id string) error {
	if a.bsky == nil {
		return errBlueskyOff
	}
	a.sendMu.Lock()
	defer a.sendMu.Unlock()
	now := a.now()
	var p Post
	due := false
	a.store.view(func(d *Data) {
		if q := d.post(id); q != nil && q.SendBluesky && q.Bluesky == nil && q.live(now) {
			p, due = *q, true
		}
	})
	if !due {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s, err := a.bsky.post(ctx, a.blueskyCardFor(p), now)
	if err != nil {
		log.Printf("bluesky %s: %v", p.Slug, err)
	} else {
		log.Printf("bluesky %s: sent, %s", p.Slug, s.URL)
	}
	uerr := a.store.update(func(d *Data) error {
		q := d.post(id)
		if q == nil {
			return errNoChange
		}
		if err != nil {
			q.BlueskyError, q.BlueskyRetryAt = err.Error(), time.Time{}
			if transient(err) && q.BlueskyTries < len(blueskyRetries) {
				q.BlueskyRetryAt = now.Add(blueskyRetries[q.BlueskyTries])
				q.BlueskyTries++
			}
			return nil
		}
		q.Bluesky, q.BlueskyError, q.BlueskyTries, q.BlueskyRetryAt = &s, "", 0, time.Time{}
		return nil
	})
	if uerr != nil {
		log.Printf("bluesky %s: recording the result: %v", p.Slug, uerr)
	}
	return err
}

// sendDue sends the posts that asked for Bluesky and have gone live since,
// scheduled ones included, and the failed ones whose next try has come
// (blueskyRetries). Other failures wait for the admin to save the post
// again, so a broken setup does not retry every minute. It stops between
// posts once ctx ends.
func (a *App) sendDue(ctx context.Context) {
	if a.bsky == nil {
		return
	}
	now := a.now()
	var ids []string
	a.store.view(func(d *Data) {
		for _, p := range d.Posts {
			if p.blueskyDue(now) {
				ids = append(ids, p.ID)
			}
		}
	})
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		a.sendBluesky(id)
	}
}

// runSender checks for due posts every minute until ctx ends.
func (a *App) runSender(ctx context.Context) {
	if a.bsky == nil {
		return
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.sendDue(ctx)
		}
	}
}
