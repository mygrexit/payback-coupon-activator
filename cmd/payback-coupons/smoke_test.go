package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mygrexit/payback-coupon-activator/internal/paybacktest"
)

// notifyToken stands in for a notification service token; it must never
// appear in the program's output.
const notifyToken = "smoke-notify-token-4711"

// TestSmoke builds the binary and runs it with --once, as a user would,
// against the local fake site (internal/paybacktest), never payback.de.
// The environment holds only what the test sets, so no real cookie file
// or setting can leak in.
func TestSmoke(t *testing.T) {
	chrome := paybacktest.FindChrome(t)
	bin := filepath.Join(t.TempDir(), "payback-coupons")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	var (
		mu       sync.Mutex
		messages []string
	)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		messages = append(messages, string(body))
		mu.Unlock()
	}))
	t.Cleanup(hook.Close)
	notifyURL := "generic://" + strings.TrimPrefix(hook.URL, "http://") + "/hook/" + notifyToken + "?disabletls=yes"

	baseEnv := func(couponsURL, cookieFile string) []string {
		env := []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + t.TempDir(),
			"CHROME_PATH=" + chrome,
			"PAYBACK_COUPONS_URL=" + couponsURL,
			"COOKIES_FILE=" + cookieFile,
			"NOTIFY_URL=" + notifyURL,
		}
		// Same rule as the browser tests: CI runners need no sandbox.
		if os.Getenv("CI") != "" {
			env = append(env, "CHROME_NO_SANDBOX=true")
		}
		return env
	}
	run := func(t *testing.T, env []string) (string, int) {
		t.Helper()
		mu.Lock()
		messages = nil
		mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "--once")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		code := 0
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			code = exitErr.ExitCode()
		} else if err != nil {
			t.Fatalf("run: %v\n%s", err, out)
		}
		for _, secret := range []string{notifyToken, paybacktest.ValidSession} {
			if strings.Contains(string(out), secret) {
				t.Errorf("output contains secret %q:\n%s", secret, out)
			}
		}
		if strings.Contains(string(out), "panic:") {
			t.Errorf("program crashed:\n%s", out)
		}
		return string(out), code
	}
	notified := func(t *testing.T, want string) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if len(messages) != 1 || !strings.Contains(messages[0], want) {
			t.Errorf("notifications = %q, want one containing %q", messages, want)
		}
	}

	t.Run("activates coupons and saves refreshed cookies", func(t *testing.T) {
		f, srv, cookieFile := paybacktest.Start(t, paybacktest.ValidSession)
		// The broken coupon waits for the confirm timeout on every pass;
		// the activator tests cover it, the smoke test stays fast.
		f.MarkActivated(paybacktest.CouponBroken)
		env := append(baseEnv(srv.URL+"/coupons", cookieFile), "NOTIFY_ON_SUCCESS=true")
		out, code := run(t, env)
		if code != 0 {
			t.Fatalf("exit code %d, want 0:\n%s", code, out)
		}
		if !strings.Contains(out, "4 activated, 0 failed, 0 still pending") {
			t.Errorf("output has no run summary:\n%s", out)
		}
		if !f.Activated(paybacktest.CouponPlain1) {
			t.Error("coupon not activated on the fake server")
		}
		saved, err := os.ReadFile(cookieFile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(saved), "refreshed") {
			t.Errorf("cookie file was not rewritten with the refreshed cookie:\n%s", saved)
		}
		notified(t, "4 activated")
	})

	t.Run("expired session ends with an error and a notification", func(t *testing.T) {
		_, srv, cookieFile := paybacktest.Start(t, "stale")
		out, code := run(t, baseEnv(srv.URL+"/coupons", cookieFile))
		if code != 1 {
			t.Fatalf("exit code %d, want 1:\n%s", code, out)
		}
		if !strings.Contains(out, "Activation run failed") {
			t.Errorf("output has no error:\n%s", out)
		}
		notified(t, "session expired")
	})

	t.Run("invalid setting stops at startup and names it", func(t *testing.T) {
		env := append(baseEnv("http://127.0.0.1:1/coupons", filepath.Join(t.TempDir(), "cookies.json")), "RUN_AT=25:00")
		out, code := run(t, env)
		if code != 2 || !strings.Contains(out, "RUN_AT") {
			t.Errorf("exit code %d, want 2 and a message naming RUN_AT:\n%s", code, out)
		}
	})
}
