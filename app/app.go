package app

import (
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

const (
	DisplayName = "AltNotepad"
	Website     = "https://altbins.pro/altnotepad/"
	DocsURL     = Website + "docs/"
	Author      = "Ivan Poluianov"
	License     = "MIT"

	copyrightStartYear = 2026
)

// Version is set at build time from the git tag:
// -ldflags "-X github.com/ipoluianov/altnotepad/app.Version=<tag>"
var Version = "dev"

// Copyright returns "Copyright © 2026-<current year> <author>"
func Copyright() string {
	years := fmt.Sprint(copyrightStartYear)
	if y := time.Now().Year(); y > copyrightStartYear {
		years = fmt.Sprintf("%d-%d", copyrightStartYear, y)
	}
	return "Copyright © " + years + " " + Author
}

// OpenSiteURL opens a page of the site; the UTM tags tell which place
// in the app the visit came from (campaign)
func OpenSiteURL(pageURL string, campaign string) error {
	q := url.Values{}
	q.Set("utm_source", "altnotepad")
	q.Set("utm_medium", "app")
	q.Set("utm_campaign", campaign)
	q.Set("utm_content", Version)
	return OpenURL(pageURL + "?" + q.Encode())
}

// NoExternal stops OpenURL, OpenInFileManager and RunCommand from starting
// programs: for the tests
var NoExternal bool

// OpenURL opens the url in the default browser
func OpenURL(url string) error {
	if NoExternal {
		return nil
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// OpenInFileManager shows the file in the file manager of the system
func OpenInFileManager(path string) error {
	if NoExternal {
		return nil
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", "/select,", path)
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	return cmd.Start()
}

// RunCommand starts a command line in the shell of the system, without waiting for it
func RunCommand(cmdline string) error {
	if NoExternal {
		return nil
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", "start", "", cmdline)
	} else {
		cmd = exec.Command("sh", "-c", cmdline)
	}
	return cmd.Start()
}
