// Package paybacktest provides a fake payback.de coupon site for tests.
// Nothing in it touches the real site.
//
// Each behaviour of the fake names its source. "Live" means it was seen on
// payback.de on that date; "assumed" means it was never seen on the real
// site and only reflects what the activator is built to handle. The tests in
// internal/activator pin the behaviours the activator depends on; markup
// the activator never reads (marked as such below) can change unnoticed.
package paybacktest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mygrexit/payback-coupon-activator/internal/cookies"
)

// SessionCookie is the cookie the fake checks; ValidSession is the only
// value it accepts. RefreshedCookie is set on every coupon page load.
const (
	SessionCookie   = "sess"
	ValidSession    = "fake-session-7f3a9c"
	RefreshedCookie = "refreshed"
	CouponsPath     = "/coupons"
)

// Coupon IDs on the fake page.
const (
	CouponDetails = 1 // activatable, with a "Details" button first
	CouponPlain1  = 2 // activatable
	CouponPlain2  = 3 // activatable
	CouponCode    = 4 // needs a code: has no activation button
	CouponLate    = 5 // activatable, appears from the second page load on
	CouponSoon    = 6 // disabled "Bald verfügbar" button
	CouponBroken  = 7 // the server rejects its activation
)

// FindChrome returns the Chrome/Chromium binary from CHROME_PATH or PATH
// and skips the test when there is none.
func FindChrome(t testing.TB) string {
	t.Helper()
	if p := os.Getenv("CHROME_PATH"); p != "" {
		return p
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	t.Skip("no Chromium/Chrome binary found; skipping browser tests")
	return ""
}

type coupon struct {
	ID      int    `json:"id"`
	Partner string `json:"partner"`
	Title   string `json:"title"`
	Code    bool   `json:"code"`
	Broken  bool   `json:"broken"`
	Details bool   `json:"details"`
	Soon    bool   `json:"soon"`
}

// Fake imitates the coupon page: client-rendered, cookie-gated,
// activation via fetch, and one coupon that only appears after the first
// page load.
type Fake struct {
	mu        sync.Mutex
	loads     int
	activated map[int]bool
	delay     time.Duration
}

// NoSandbox reports whether browser tests must run Chromium without its
// sandbox: on CI runners and in containers, signalled by CI being set.
func NoSandbox() bool { return os.Getenv("CI") != "" }

// New returns a fake with every coupon pending.
func New() *Fake { return &Fake{activated: map[int]bool{}} }

// Start serves a new fake on a local test server and writes a cookie file
// with session as the session cookie value. Everything is cleaned up
// when the test ends.
func Start(t testing.TB, session string) (f *Fake, srv *httptest.Server, cookieFile string) {
	t.Helper()
	f = New()
	srv = httptest.NewServer(f.Handler())
	t.Cleanup(srv.Close)

	cookieFile = filepath.Join(t.TempDir(), "cookies.json")
	err := cookies.Save(cookieFile, []cookies.Cookie{
		{Name: SessionCookie, Value: session, Domain: "127.0.0.1", Path: "/", Expires: time.Now().Add(time.Hour)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, srv, cookieFile
}

// SetDelay sets the latency of every activation request. Assumed:
// activation requests can be slow.
func (f *Fake) SetDelay(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delay = d
}

// MarkActivated marks coupons as already activated.
func (f *Fake) MarkActivated(ids ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		f.activated[id] = true
	}
}

// Activated reports whether the server recorded an activation of id.
func (f *Fake) Activated(id int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.activated[id]
}

// Handler serves these paths:
//
//	/coupons    the coupon page, or the logged-out behaviour without a valid session
//	/activate   the activation request a coupon button sends
//	/login      a login form
//	/challenge  a bot check page
//	/unknown    a page that is neither (e.g. maintenance)
func (f *Fake) Handler() http.Handler {
	coupons := []coupon{
		// Live 2026-10-10: partner coupons with a "Jetzt aktivieren"
		// button (selectors.go). Assumed: some cards have another button
		// ("Details") in the same list that navigates away (/details) and
		// must never be clicked.
		{ID: CouponDetails, Partner: "dm", Title: "10fach Punkte", Details: true},
		{ID: CouponPlain1, Partner: "ARAL", Title: "5fach Punkte"},
		{ID: CouponPlain2, Partner: "REWE", Title: "3fach Punkte"},
		// Live 2026-10-10: code coupons show "Zur Code-Eingabe" and have
		// no "-not_activated" button (selectors.go). Assumed: their button
		// test ID ends in "-code" (the activator never reads it).
		{ID: CouponCode, Partner: "Otto", Title: "Code eingeben", Code: true},
		// Assumed: a coupon that is not yet activatable has a disabled button.
		{ID: CouponSoon, Partner: "Lidl", Title: "ab morgen", Soon: true},
		// Assumed: the server can reject an activation; the button stays.
		{ID: CouponBroken, Partner: "Penny", Title: "Serverfehler", Broken: true},
	}
	// Assumed: more coupons can load after the first render.
	late := coupon{ID: CouponLate, Partner: "Amazon", Title: "2fach Punkte"}

	mux := http.NewServeMux()
	mux.HandleFunc(CouponsPath, func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(SessionCookie); err != nil || c.Value != ValidSession {
			// Assumed (selectors.go: "The exact logged-out page is not
			// verified"): logged out, the page either redirects to the
			// login page or first renders coupon teasers and then
			// redirects client-side.
			if r.URL.Query().Has("teaser") {
				io.WriteString(w, `<html><body><div data-testid="not-activated-coupons-section"></div>
<script>setTimeout(() => { location.href = "/login"; }, 150);</script></body></html>`)
				return
			}
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		f.mu.Lock()
		f.loads++
		list := append([]coupon(nil), coupons...)
		if f.loads > 1 {
			list = append(list, late)
		}
		var pending, done []coupon
		for _, c := range list {
			if f.activated[c.ID] {
				done = append(done, c)
			} else {
				pending = append(pending, c)
			}
		}
		f.mu.Unlock()

		// Assumed (README "How it works"): Payback may renew the session
		// during a run.
		http.SetCookie(w, &http.Cookie{Name: RefreshedCookie, Value: "yes", Path: "/", MaxAge: 3600})
		p, _ := json.Marshal(pending)
		d, _ := json.Marshal(done)
		fmt.Fprintf(w, couponPageHTML, p, d)
	})
	mux.HandleFunc("/activate", func(w http.ResponseWriter, r *http.Request) {
		var id int
		fmt.Sscan(r.URL.Query().Get("id"), &id)
		f.mu.Lock()
		delay := f.delay
		f.mu.Unlock()
		time.Sleep(delay)
		if r.URL.Query().Has("broken") {
			http.Error(w, "nope", http.StatusInternalServerError)
			return
		}
		f.mu.Lock()
		f.activated[id] = true
		f.mu.Unlock()
	})
	// Assumed: a login page has a visible password field (selectors.go).
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><body><form><input name="u"><input type="password" name="p"><button>Login</button></form></body></html>`)
	})
	// Assumed: generic bot check markers (title "Just a moment...",
	// #challenge-form); the challenge payback.de shows was never captured.
	mux.HandleFunc("/challenge", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><head><title>Just a moment...</title></head><body><div id="challenge-form"></div></body></html>`)
	})
	// Assumed: a page with no coupons, login or bot check markers
	// (e.g. maintenance).
	mux.HandleFunc("/unknown", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><body><h1>Wartungsarbeiten</h1></body></html>`)
	})
	return mux
}

// couponPageHTML imitates the coupon page.
//
// Live 2026-10-10 (selectors.go): the test IDs not-activated-coupons-section,
// not-activated-coupon-item-<ID>, coupon-partner-logo-<ID> (img alt),
// coupon-headline-<ID>, coupon-headline-description-<ID> and
// coupon-button-<ID>-not_activated; code coupons have no "-not_activated"
// button; an activated coupon leaves the not-activated section.
//
// Live 2026-11-10 (selectors.go): the logged-in header shows
// header-points-balance and a user icon instead of a log-out link.
//
// Assumed, never read by the activator: the other test IDs (header,
// header-auth-info, header-user-icon, not-activated-coupons-headline,
// activated-coupons-section, activated-coupon-item-<ID>, coupon-<ID>,
// coupon-button-list-<ID>). Assumed: the list renders client-side after a
// short delay, and a button is disabled while its request is in flight.
const couponPageHTML = `<!doctype html><html><body><header data-testid="header"><div data-testid="header-auth-info"><div data-testid="header-points-balance"><p>21.053 °P</p></div><button data-testid="header-user-icon"></button></div></header><main id="app">loading…</main><script>
const pending = %s || [];
const done = %s || [];
setTimeout(() => {
  const app = document.getElementById("app");
  app.innerHTML = '<div data-testid="not-activated-coupons-section"><p data-testid="not-activated-coupons-headline">Nicht aktiviert</p></div>' +
                  '<div data-testid="activated-coupons-section"></div>';
  const open = app.children[0], active = app.children[1];
  const card = (c, prefix) => {
    const item = document.createElement("div");
    item.setAttribute("data-testid", prefix + c.id);
    item.innerHTML =
      '<div data-testid="coupon-' + c.id + '">' +
      '<div data-testid="coupon-partner-logo-' + c.id + '"><img alt="' + c.partner + '"></div>' +
      '<div data-testid="coupon-headline-' + c.id + '">' + c.title + '</div>' +
      '<p data-testid="coupon-headline-description-' + c.id + '">auf den Einkauf!*</p>' +
      '<div data-testid="coupon-button-list-' + c.id + '"></div></div>';
    return item;
  };
  for (const c of done) active.appendChild(card(c, "activated-coupon-item-"));
  for (const c of pending) {
    const item = card(c, "not-activated-coupon-item-");
    const list = item.querySelector('[data-testid^="coupon-button-list-"]');
    if (c.details) {
      const d = document.createElement("button");
      d.textContent = "Details";
      d.onclick = () => { location.href = "/details"; };
      list.appendChild(d);
    }
    const b = document.createElement("button");
    if (c.code) {
      b.textContent = "Zur Code-Eingabe";
      b.setAttribute("data-testid", "coupon-button-" + c.id + "-code");
    } else {
      b.textContent = c.soon ? "Bald verfügbar" : "Jetzt aktivieren";
      b.setAttribute("data-testid", "coupon-button-" + c.id + "-not_activated");
    }
    b.disabled = !!c.soon;
    b.onclick = () => {
      if (c.code) return;
      b.disabled = true; // in flight
      fetch("/activate?id=" + c.id + (c.broken ? "&broken" : ""), {method: "POST"}).then((r) => {
        if (!r.ok) { b.disabled = false; return; }
        item.remove();
        active.appendChild(card(c, "activated-coupon-item-"));
      });
    };
    list.appendChild(b);
    open.appendChild(item);
  }
}, 200);
</script></body></html>`
