package main

// setup_remove.go: the two removals the desktop app and its system uninstaller need, with no page (openspec add-desktop-app, D5): everything the setup installed
// in a folder, and only the icons an archive install left.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"veritmo/internal/setup"
)

// removeEverything is `veritmo setup --remove-all --dir <folder> [--with-data]`: what the uninstaller of the app runs. It stops the server of the install, takes
// away every item the record lists (engines, programs, models) and the files of the setup itself, and keeps the person's data unless withData says otherwise.
// A folder with no install is not an error: the uninstaller of the system must be able to run twice. Exit 0 done or nothing to do, 1 it could not, 2 it cannot be
// done this way (a Docker install).
func removeEverything(dir string, withData bool, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	plan, err := setup.PlanUninstall(dir, setup.UninstallRequest{Mode: setup.ModeAll, WithData: withData})
	var ue setup.UninstallError
	switch {
	case errors.As(err, &ue) && ue.Code == setup.CodeNoRecord:
		fmt.Fprintf(stdout, "There is no install of Veritmo in %s: nothing to remove.\n", dir)
		return 0
	case errors.As(err, &ue) && ue.Code == setup.CodeDocker:
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 2
	case err != nil:
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	if err := setup.StopServer(ctx, dir, true); err != nil { // a server of the install that cannot be stopped would keep its files open
		fmt.Fprintf(stderr, "warning: the server of this install was not stopped: %v\n", err)
	}
	res, err := setup.ExecuteUninstall(ctx, dir, plan, withData)
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Removed %d files from %s (%d bytes).\n", res.RemovedFiles, dir, res.FreedBytes)
	for _, k := range res.Kept {
		fmt.Fprintf(stdout, "Left: %s (%s)\n", k.Path, k.Why)
	}
	return 0
}

// removeIcons is `veritmo setup --remove-icons --dir <folder>`: the desktop app runs it when it finds an install made by the archive, whose icons the app
// replaces. The install is not touched.
func removeIcons(dir string, stdout, stderr io.Writer) int {
	n, left, err := setup.RemoveIcons(dir)
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Removed %d icons and entries of the archive install in %s.\n", n, dir)
	for _, k := range left {
		fmt.Fprintf(stdout, "Left: %s (%s)\n", k.Path, k.Why)
	}
	return 0
}
