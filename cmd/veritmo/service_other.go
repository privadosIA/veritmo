//go:build !unix

package main

// ownerOf has no answer where there are no user ids: `veritmo service` is for Linux.
func ownerOf(string) (uid, gid string, ok bool) { return "", "", false }
