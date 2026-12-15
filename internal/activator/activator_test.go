package activator

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mygrexit/payback-coupon-activator/internal/cookies"
	"github.com/mygrexit/payback-coupon-activator/internal/paybacktest"
)

func testOpts(t *testing.T, url, cookieFile string) Options {
	return Options{
		CouponsURL:     url,
		CookiesFile:    cookieFile,
		ChromePath:     paybacktest.FindChrome(t),
		NoSandbox:      paybacktest.NoSandbox(),
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		RunTimeout:     90 * time.Second,
		PageTimeout:    3 * time.Second,
		ClickDelay:     150 * time.Millisecond,
		ConfirmTimeout: 2 * time.Second,
		SettleDelay:    300 * time.Millisecond,
		PollInterval:   50 * time.Millisecond,
	}
}

func TestRunActivatesAllPendingCoupons(t *testing.T) {
	f, srv, cookieFile := paybacktest.Start(t, paybacktest.ValidSession)
	sum, err := Run(context.Background(), testOpts(t, srv.URL+paybacktest.CouponsPath, cookieFile))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Pending excludes the disabled "ab morgen" coupon and the code-only
	// coupon; the server-rejected coupon stays pending; the late coupon is
	// picked up in the second pass; "Details" buttons are never clicked.
	want := Summary{Pending: 4, Activated: 4, Failed: 1, Remaining: 1, CookiesSaved: true}
	if sum != want {
		t.Errorf("summary = %+v, want %+v", sum, want)
	}
	for _, id := range []int{paybacktest.CouponDetails, paybacktest.CouponPlain1, paybacktest.CouponPlain2, paybacktest.CouponLate} {
		if !f.Activated(id) {
			t.Errorf("coupon %d not activated on server", id)
		}
	}

	saved, err := cookies.Load(cookieFile)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range saved {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); !strings.Contains(got, paybacktest.SessionCookie) || !strings.Contains(got, paybacktest.RefreshedCookie) {
		t.Errorf("saved cookies = %s, want sess and refreshed", got)
	}
}

// Activation slower than the click delay must still be confirmed.
func TestRunSlowActivation(t *testing.T) {
	f, srv, cookieFile := paybacktest.Start(t, paybacktest.ValidSession)
	f.SetDelay(600 * time.Millisecond)
	sum, err := Run(context.Background(), testOpts(t, srv.URL+paybacktest.CouponsPath, cookieFile))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := Summary{Pending: 4, Activated: 4, Failed: 1, Remaining: 1, CookiesSaved: true}
	if sum != want {
		t.Errorf("summary = %+v, want %+v", sum, want)
	}
}

// Hitting the run time limit keeps partial results and still saves the
// refreshed cookies.
func TestRunTimeLimit(t *testing.T) {
	f, srv, cookieFile := paybacktest.Start(t, paybacktest.ValidSession)
	f.SetDelay(400 * time.Millisecond)
	opts := testOpts(t, srv.URL+paybacktest.CouponsPath, cookieFile)
	opts.RunTimeout = 2 * time.Second
	sum, err := Run(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "time limit") {
		t.Fatalf("err = %v, want time limit error", err)
	}
	if sum.Activated == 0 || !sum.CookiesSaved {
		t.Errorf("summary = %+v, want partial activations and saved cookies", sum)
	}
}

func TestRunNothingPending(t *testing.T) {
	f, srv, cookieFile := paybacktest.Start(t, paybacktest.ValidSession)
	f.MarkActivated(paybacktest.CouponDetails, paybacktest.CouponPlain1, paybacktest.CouponPlain2,
		paybacktest.CouponCode, paybacktest.CouponLate, paybacktest.CouponSoon, paybacktest.CouponBroken)
	sum, err := Run(context.Background(), testOpts(t, srv.URL+paybacktest.CouponsPath, cookieFile))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if sum != (Summary{CookiesSaved: true}) {
		t.Errorf("summary = %+v, want only CookiesSaved", sum)
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name   string
		cookie string
		path   string
		want   error
	}{
		{"session expired", "stale", paybacktest.CouponsPath, ErrSessionExpired},
		{"login after coupon teaser", "stale", paybacktest.CouponsPath + "?teaser=1", ErrSessionExpired},
		{"bot check", paybacktest.ValidSession, "/challenge", ErrBotCheck},
		{"unknown page", paybacktest.ValidSession, "/unknown", ErrPageChanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, srv, cookieFile := paybacktest.Start(t, tt.cookie)
			before, _ := os.ReadFile(cookieFile)

			_, err := Run(context.Background(), testOpts(t, srv.URL+tt.path, cookieFile))
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			after, _ := os.ReadFile(cookieFile)
			if string(before) != string(after) {
				t.Error("cookie file must not be rewritten after a failed run")
			}
		})
	}
}

func TestRunWithoutMatchingCookies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.json")
	if err := cookies.Save(path, []cookies.Cookie{{Name: "x", Value: "y", Domain: ".example.com", Path: "/"}}); err != nil {
		t.Fatal(err)
	}
	// No browser needed: fails before Chromium starts.
	_, err := Run(context.Background(), Options{CouponsURL: "https://www.payback.de/coupons", CookiesFile: path})
	if !errors.Is(err, ErrSessionExpired) {
		t.Errorf("err = %v, want ErrSessionExpired", err)
	}
}
