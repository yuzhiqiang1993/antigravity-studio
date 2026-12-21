//go:build darwin

package hud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const darwinListOpenWithJXA = `
ObjC.import("AppKit");
function run(argv) {
  var p = argv[0];
  var url = $.NSURL.fileURLWithPath(p);
  var ws = $.NSWorkspace.sharedWorkspace;
  var defUrl = ws.URLForApplicationToOpenURL(url);
  var defPath = defUrl ? ObjC.unwrap(defUrl.path) : null;
  var urls = ws.URLsForApplicationsToOpenURL(url);
  var seen = {};
  var apps = [];
  if (urls) {
    var count = urls.count;
    for (var i = 0; i < count; i++) {
      var u = urls.objectAtIndex(i);
      var ap = ObjC.unwrap(u.path);
      if (!ap || seen[ap]) continue;
      seen[ap] = true;
      var base = ap.split("/").pop().replace(/\.app$/i, "");
      apps.push({ name: base, path: ap, is_default: ap === defPath });
    }
  }
  if (defPath && !seen[defPath]) {
    var base = defPath.split("/").pop().replace(/\.app$/i, "");
    apps.unshift({ name: base, path: defPath, is_default: true });
  }
  apps.sort(function(a, b) {
    if (a.is_default !== b.is_default) return a.is_default ? -1 : 1;
    return a.name.localeCompare(b.name);
  });
  var defObj = defPath ? { name: defPath.split("/").pop().replace(/\.app$/i, ""), path: defPath, is_default: true } : null;
  return JSON.stringify({ default_app: defObj, apps: apps.slice(0, 16) });
}
`

const darwinCopyFilesJXA = `
ObjC.import("AppKit");
function run(argv) {
  var pb = $.NSPasteboard.generalPasteboard;
  pb.clearContents;
  var arr = $.NSMutableArray.alloc.init;
  for (var i = 0; i < argv.length; i++) {
    arr.addObject($.NSURL.fileURLWithPath(argv[i]));
  }
  return pb.writeObjects(arr) ? "ok" : "fail";
}
`

func platformRevealFile(ctx context.Context, target string) error {
	return exec.CommandContext(ctx, "open", "-R", target).Run()
}

func platformOpenFile(ctx context.Context, target string) error {
	return exec.CommandContext(ctx, "open", target).Run()
}

func platformOpenFileWithApp(ctx context.Context, target, appPath string) error {
	return exec.CommandContext(ctx, "open", "-a", appPath, target).Run()
}

func platformListOpenWithApps(ctx context.Context, target string) (*fileActionOpenApp, []fileActionOpenApp) {
	runCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(runCtx, "osascript", "-l", "JavaScript", "-e", darwinListOpenWithJXA, target).Output()
	if err != nil {
		return nil, nil
	}
	var parsed struct {
		DefaultApp *fileActionOpenApp  `json:"default_app"`
		Apps       []fileActionOpenApp `json:"apps"`
	}
	if json.Unmarshal(bytes.TrimSpace(out), &parsed) != nil {
		return nil, nil
	}
	return parsed.DefaultApp, parsed.Apps
}

func platformCopyFilesToClipboard(ctx context.Context, paths []string) error {
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	args := append([]string{"-l", "JavaScript", "-e", darwinCopyFilesJXA}, paths...)
	out, err := exec.CommandContext(runCtx, "osascript", args...).CombinedOutput()
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) != "ok" {
		return errors.New("NSPasteboard writeObjects failed")
	}
	return nil
}

func platformCopyTextToClipboard(ctx context.Context, text string) error {
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func platformPromptSaveAs(ctx context.Context, sourcePath, lang string) (string, bool, error) {
	promptText := model.LocalizedText(lang, "另存为...", "Save As...")
	script := strings.Join([]string{
		"on run argv",
		"  set defaultName to item 1 of argv",
		"  set defaultDir to POSIX file (item 2 of argv)",
		"  set promptText to item 3 of argv",
		"  set targetFile to choose file name with prompt promptText default name defaultName default location defaultDir",
		"  return POSIX path of targetFile",
		"end run",
	}, "\n")
	cmd := exec.CommandContext(ctx, "osascript", "-e", script, filepath.Base(sourcePath), filepath.Dir(sourcePath), promptText)
	out, err := cmd.CombinedOutput()
	if err != nil {
		lower := strings.ToLower(string(out) + " " + err.Error())
		if strings.Contains(lower, "-128") || strings.Contains(lower, "user canceled") || strings.Contains(lower, "cancelled") {
			return "", true, nil
		}
		return "", false, err
	}
	return strings.TrimSpace(string(out)), false, nil
}
