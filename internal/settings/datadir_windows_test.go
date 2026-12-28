package settings

import (
	"os"
	"testing"
)

func TestUserDataDirIsLocalAppData(t *testing.T) {
	want := os.Getenv("LOCALAPPDATA")
	if want == "" {
		t.Skip("LOCALAPPDATA not set")
	}
	got, err := UserDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("UserDataDir() = %q, want %q", got, want)
	}
}
