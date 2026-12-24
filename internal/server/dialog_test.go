package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func runnerReturning(out string, err error) dialogRunner {
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte(out), err
	}
}

func TestChooseSavePathForPlatforms(t *testing.T) {
	notFound := &exec.Error{Name: "missing", Err: exec.ErrNotFound}

	t.Run("darwin success", func(t *testing.T) {
		r := chooseSavePathFor("darwin", "Trip.kml", runnerReturning("/Users/me/Trip.kml\n", nil))
		if !r.Available || r.Cancelled || r.Path != "/Users/me/Trip.kml" {
			t.Fatalf("unexpected: %+v", r)
		}
	})
	t.Run("darwin cancel", func(t *testing.T) {
		r := chooseSavePathFor("darwin", "Trip.kml", runnerReturning("", errors.New("command failed: User canceled.")))
		if !r.Available || !r.Cancelled || r.Path != "" {
			t.Fatalf("unexpected: %+v", r)
		}
	})
	t.Run("darwin unavailable", func(t *testing.T) {
		r := chooseSavePathFor("darwin", "Trip.kml", runnerReturning("", notFound))
		if r.Available || r.Cancelled || r.Error == "" {
			t.Fatalf("unexpected: %+v", r)
		}
	})
	t.Run("windows success", func(t *testing.T) {
		r := chooseSavePathFor("windows", "Trip.kml", runnerReturning(`C:\Maps\Trip.kml`+"\r\n", nil))
		if !r.Available || r.Cancelled || r.Path != `C:\Maps\Trip.kml` {
			t.Fatalf("unexpected: %+v", r)
		}
	})
	t.Run("windows cancel", func(t *testing.T) {
		r := chooseSavePathFor("windows", "Trip.kml", runnerReturning("__KMLVIEWER_CANCELLED__", nil))
		if !r.Available || !r.Cancelled {
			t.Fatalf("unexpected: %+v", r)
		}
	})
	t.Run("linux zenity success", func(t *testing.T) {
		r := chooseSavePathFor("linux", "Trip.kml", runnerReturning("/home/me/Trip.kml\n", nil))
		if !r.Available || r.Cancelled || r.Path != "/home/me/Trip.kml" {
			t.Fatalf("unexpected: %+v", r)
		}
	})
	t.Run("linux zenity cancel", func(t *testing.T) {
		_, exitOne := exec.Command("sh", "-c", "exit 1").Output()
		r := chooseSavePathFor("linux", "Trip.kml", runnerReturning("", exitOne))
		if !r.Available || !r.Cancelled || r.Path != "" {
			t.Fatalf("unexpected: %+v", r)
		}
	})
	t.Run("linux fallback to kdialog", func(t *testing.T) {
		calls := 0
		r := chooseSavePathFor("linux", "Trip.kml", func(ctx context.Context, name string, args ...string) ([]byte, error) {
			calls++
			if name == "zenity" {
				return nil, notFound
			}
			if name == "kdialog" {
				return []byte("/home/me/from-kdialog.kml\n"), nil
			}
			return nil, notFound
		})
		if calls != 2 || !r.Available || r.Path != "/home/me/from-kdialog.kml" {
			t.Fatalf("unexpected: %+v (calls=%d)", r, calls)
		}
	})
	t.Run("linux no dialog tool", func(t *testing.T) {
		r := chooseSavePathFor("linux", "Trip.kml", runnerReturning("", notFound))
		if r.Available || r.Cancelled || !strings.Contains(r.Error, "zenity") {
			t.Fatalf("unexpected: %+v", r)
		}
	})
}

func TestDialogScriptQuoting(t *testing.T) {
	var gotArgs []string
	r := chooseSavePathFor("darwin", `My "Trip".kml`, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("/tmp/out.kml\n"), nil
	})
	if !r.Available || r.Path != "/tmp/out.kml" || len(gotArgs) < 2 || gotArgs[0] != "-e" {
		t.Fatalf("unexpected args: %v", gotArgs)
	}
	if !strings.Contains(gotArgs[1], `default name "My \"Trip\".kml"`) {
		t.Fatalf("apple script not quoted properly: %s", gotArgs[1])
	}

	gotArgs = nil
	_ = chooseSavePathFor("windows", "Bob's Trip.kml", func(ctx context.Context, name string, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("__KMLVIEWER_CANCELLED__"), nil
	})
	joined := strings.Join(gotArgs, " ")
	if !strings.Contains(joined, "Bob''s Trip.kml") {
		t.Fatalf("powershell not quoted properly: %s", joined)
	}
}

func TestChooseSavePathEndpoint(t *testing.T) {
	s := newTestServer(t)
	s.dialog = func(defaultName string) dialogResult {
		return dialogResult{Path: "/tmp/" + defaultName, Available: true}
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/choose-save-path",
		strings.NewReader(`{"defaultName":"picked.kml"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var r dialogResult
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if !r.Available || r.Path != "/tmp/picked.kml" {
		t.Fatalf("unexpected endpoint result: %+v", r)
	}

	s.dialog = func(defaultName string) dialogResult {
		return dialogResult{Cancelled: true, Available: true}
	}
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/choose-save-path", bytes.NewReader(nil)))
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if !r.Cancelled {
		t.Fatalf("expected cancelled: %+v", r)
	}
}
