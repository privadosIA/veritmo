//go:build unix

package main

import (
	"os"
	"strconv"
	"syscall"
)

// ownerOf is the user and group ids of a folder.
func ownerOf(path string) (uid, gid string, ok bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", "", false
	}
	st, isStat := fi.Sys().(*syscall.Stat_t)
	if !isStat {
		return "", "", false
	}
	return strconv.Itoa(int(st.Uid)), strconv.Itoa(int(st.Gid)), true
}
