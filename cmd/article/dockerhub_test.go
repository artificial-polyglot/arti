package main

import "testing"

// Needs the network: Docker Hub's public registry, asked anonymously.
// garyngriswold/arti2 is not used, because it is about to become private.
func TestHubTagExistsPublic(t *testing.T) {
	if testing.Short() {
		t.Skip("needs the network")
	}
	for tag, want := range map[string]bool{"latest": true, "no-such-tag-9.9.9": false} {
		got, err := hubTagExists("library/alpine", tag, "")
		if err != nil || got != want {
			t.Errorf("alpine:%s exists = %v, %v; want %v", tag, got, err, want)
		}
	}
}
