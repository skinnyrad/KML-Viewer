package server

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type dialogRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

var defaultDialogRunner dialogRunner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

type dialogResult struct {
	Path      string `json:"path,omitempty"`
	Cancelled bool   `json:"cancelled"`
	Available bool   `json:"available"`
	Error     string `json:"error,omitempty"`
}

// chooseSavePath opens the native OS "Save As" dialog on the machine running the
// server. It never modifies application state; callers pass the returned path to
// /api/save or /api/export-to-path.
func chooseSavePath(defaultName string) dialogResult {
	return chooseSavePathFor(runtime.GOOS, defaultName, defaultDialogRunner)
}

func chooseSavePathFor(goos, defaultName string, run dialogRunner) dialogResult {
	if defaultName == "" {
		defaultName = "export.kml"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	switch goos {
	case "darwin":
		return darwinSaveDialog(ctx, defaultName, run)
	case "windows":
		return windowsSaveDialog(ctx, defaultName, run)
	default:
		return linuxSaveDialog(ctx, defaultName, run)
	}
}

func darwinSaveDialog(ctx context.Context, defaultName string, run dialogRunner) dialogResult {
	script := fmt.Sprintf(`POSIX path of (choose file name with prompt "Save KML file" default name %s)`, appleQuote(defaultName))
	out, err := run(ctx, "osascript", "-e", script)
	if err != nil {
		if isNotFound(err) {
			return dialogResult{Error: "osascript is not available"}
		}
		if isUserCancel(err) {
			return dialogResult{Cancelled: true, Available: true}
		}
		return dialogResult{Error: fmt.Sprintf("save dialog failed: %v", err)}
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return dialogResult{Cancelled: true, Available: true}
	}
	return dialogResult{Path: path, Available: true}
}

func windowsSaveDialog(ctx context.Context, defaultName string, run dialogRunner) dialogResult {
	const cancelled = "__KMLVIEWER_CANCELLED__"
	ps := fmt.Sprintf(
		`Add-Type -AssemblyName System.Windows.Forms; `+
			`$d = New-Object System.Windows.Forms.SaveFileDialog; `+
			`$d.Title = 'Save KML file'; `+
			`$d.FileName = %s; `+
			`$d.Filter = 'KML files (*.kml)|*.kml|All files (*.*)|*.*'; `+
			`if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Write($d.FileName) } else { [Console]::Write('%s') }`,
		psQuote(defaultName), cancelled,
	)
	out, err := run(ctx, "powershell", "-NoProfile", "-STA", "-ExecutionPolicy", "Bypass", "-Command", ps)
	if err != nil {
		if isNotFound(err) {
			return dialogResult{Error: "PowerShell is not available"}
		}
		if isUserCancel(err) {
			return dialogResult{Cancelled: true, Available: true}
		}
		return dialogResult{Error: fmt.Sprintf("save dialog failed: %v", err)}
	}
	path := strings.TrimSpace(string(out))
	if path == cancelled || path == "" {
		return dialogResult{Cancelled: true, Available: true}
	}
	return dialogResult{Path: path, Available: true}
}

func linuxSaveDialog(ctx context.Context, defaultName string, run dialogRunner) dialogResult {
	out, err := run(ctx, "zenity", "--file-selection", "--save", "--confirm-overwrite",
		"--title=Save KML file", "--filename="+defaultName)
	if err == nil {
		path := strings.TrimSpace(string(out))
		if path == "" {
			return dialogResult{Cancelled: true, Available: true}
		}
		return dialogResult{Path: path, Available: true}
	}
	if !isNotFound(err) {
		if isExitStatus(err, 1) || isUserCancel(err) {
			return dialogResult{Cancelled: true, Available: true}
		}
		return dialogResult{Error: fmt.Sprintf("save dialog failed: %v", err)}
	}

	out, err = run(ctx, "kdialog", "--saveas", defaultName, "--title", "Save KML file")
	if err == nil {
		path := strings.TrimSpace(string(out))
		if path == "" {
			return dialogResult{Cancelled: true, Available: true}
		}
		return dialogResult{Path: path, Available: true}
	}
	if isExitStatus(err, 1) || isUserCancel(err) {
		return dialogResult{Cancelled: true, Available: true}
	}
	if isNotFound(err) {
		return dialogResult{Error: "no GUI save dialog available (install zenity or kdialog)"}
	}
	return dialogResult{Error: fmt.Sprintf("save dialog failed: %v", err)}
}

func isNotFound(err error) bool {
	return errors.Is(err, exec.ErrNotFound)
}

func isExitStatus(err error, code int) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee) && ee.ExitCode() == code
}

func isUserCancel(err error) bool {
	msg := err.Error()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		msg += " " + string(ee.Stderr)
	}
	msg = strings.ToLower(msg)
	return strings.Contains(msg, "cancel") || strings.Contains(msg, "-128")
}

func appleQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

func psQuote(s string) string {
	return `'` + strings.ReplaceAll(s, `'`, `''`) + `'`
}
