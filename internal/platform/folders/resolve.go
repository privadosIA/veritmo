package folders

import (
	"os"
	"strings"

	"veritmo/internal/platform/media"
)

// The ways to fix the folders from outside, so that the choice of the person does not change them.
const (
	LockEnv  = "VERITMO_FOLDERS_LOCK"
	LockFlag = "--lock-folders"
)

// Inputs are what `serve` knows when it has to say which folders it uses.
type Inputs struct {
	// DBPath is the database, next to which the choice is kept.
	DBPath string
	// ModelsFlag, MediaFlag are --models-dir and --media-dir; LockFlag is --lock-folders.
	ModelsFlag, MediaFlag string
	LockFlag              bool
	// Getenv reads the environment (os.Getenv); ConfigDir is the folder of the user's settings (media.UserConfigDir).
	Getenv    func(string) string
	ConfigDir string
}

// Resolved is the answer: the folder of each role, where it comes from, and what to tell the user.
type Resolved struct {
	Models, Media FolderSetting
	// ProjectsDir is the folder of the projects when the choice moved them whole (layout whole); "" leaves --projects-dir as it was given.
	ProjectsDir string
	Locked      bool
	LockedBy    string
	// Warning is why the choice file was left out, when it could not be read.
	Warning error
	Choice  Choice
}

// FolderSetting is one folder with its origin.
type FolderSetting struct {
	Dir    string
	Source Source
	Layout Layout
}

// Resolve says which folder each role has. The order, for each: the choice of the person (unless the folders are locked), then the flag, then the
// variable (which includes /etc/veritmo/env and what the Proxmox script wrote), then the user file of the models, then the install.
func Resolve(in Inputs) Resolved {
	getenv := in.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	r := Resolved{}
	switch {
	case in.LockFlag:
		r.Locked, r.LockedBy = true, LockFlag
	case isTrue(getenv(LockEnv)):
		r.Locked, r.LockedBy = true, LockEnv+"=1"
	}
	if !r.Locked {
		c, err := ReadChoice(in.DBPath)
		r.Choice, r.Warning = c, err
	} else {
		r.Choice = Choice{Version: 1}
	}

	// models
	if p := r.Choice.Models; p != nil && p.Dir != "" {
		r.Models = FolderSetting{Dir: p.Dir, Source: FromChoice}
	} else if dir, src := media.ResolveModelsDirSource(in.ModelsFlag, getenv, in.ConfigDir); dir != "" {
		r.Models = FolderSetting{Dir: dir, Source: Source(src)}
	} else {
		r.Models = FolderSetting{Source: FromInstall}
	}

	// media
	switch p := r.Choice.Media; {
	case p != nil && p.Dir != "" && p.Layout == LayoutWhole:
		r.Media = FolderSetting{Source: FromChoice, Layout: LayoutWhole, Dir: p.Dir}
		r.ProjectsDir = p.Dir
	case p != nil && p.Dir != "":
		r.Media = FolderSetting{Dir: p.Dir, Source: FromChoice, Layout: LayoutLinks}
	case strings.TrimSpace(in.MediaFlag) != "":
		r.Media = FolderSetting{Dir: strings.TrimSpace(in.MediaFlag), Source: FromFlag, Layout: LayoutLinks}
	case strings.TrimSpace(getenv("MEDIA_DIR")) != "":
		r.Media = FolderSetting{Dir: strings.TrimSpace(getenv("MEDIA_DIR")), Source: FromEnv, Layout: LayoutLinks}
	default:
		r.Media = FolderSetting{Source: FromInstall, Layout: LayoutInside}
	}
	return r
}

func isTrue(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
