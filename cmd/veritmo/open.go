package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"veritmo/internal/setup"
)

// runOpen implements `veritmo open`: opens the product of an install in the browser, starting its server first when it is not running. It is what the icon
// that `veritmo setup` leaves on the desktop calls (openspec add-install-launcher).
func runOpen(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "Install folder (default: Veritmo in your home folder)")
	noBrowser := fs.Bool("no-browser", false, "Do not open the browser: print the address")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	binary, err := os.Executable()
	if err != nil {
		fmt.Fprintf(stderr, "fatal: cannot tell which program this is: %v\n", err)
		return 1
	}
	installDir := *dir
	if installDir == "" {
		installDir = setup.DefaultInstallDir()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	url, started, err := setup.OpenProduct(ctx, installDir, runtime.GOOS, binary)
	switch {
	case errors.Is(err, setup.ErrNoRecord):
		fmt.Fprintf(stderr, "fatal: there is no Veritmo installed in %s (run `veritmo setup` to install it)\n", installDir)
		return 1
	case err != nil:
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	if started {
		fmt.Fprintln(stdout, "The server was not running: it is started.")
	}
	fmt.Fprintln(stdout, url)
	if !*noBrowser {
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(stderr, "could not open the browser (%v): open %s yourself\n", err, url)
		}
	}
	return 0
}
