package core

import (
	"testing"
)

func TestCustomMirrorRoundTrip(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())

	if err := SaveCustomMirror("npm", Mirror{Name: "My Mirror", URL: "https://my.example.com"}); err != nil {
		t.Fatal(err)
	}
	m := LoadCustomMirrors()
	list, ok := m["npm"]
	if !ok || len(list) != 1 || list[0].Name != "My Mirror" || list[0].URL != "https://my.example.com" {
		t.Fatalf("unexpected: %+v", m)
	}

	// second save appends
	SaveCustomMirror("npm", Mirror{Name: "Other", URL: "https://other.example.com"})
	m = LoadCustomMirrors()
	if len(m["npm"]) != 2 {
		t.Fatalf("expected 2 mirrors, got %d", len(m["npm"]))
	}
}

func TestDeleteCustomMirror(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())

	SaveCustomMirror("npm", Mirror{Name: "One", URL: "https://one.example.com"})
	SaveCustomMirror("npm", Mirror{Name: "Two", URL: "https://two.example.com"})

	// deleting a mirror that matches name+URL removes only it
	if err := DeleteCustomMirror("npm", Mirror{Name: "One", URL: "https://one.example.com"}); err != nil {
		t.Fatal(err)
	}
	m := LoadCustomMirrors()
	if len(m["npm"]) != 1 || m["npm"][0].Name != "Two" {
		t.Fatalf("expected only 'Two' to remain: %+v", m["npm"])
	}

	// deleting a non-existent mirror is a no-op
	DeleteCustomMirror("npm", Mirror{Name: "Nope", URL: "https://nope.example.com"})
	m = LoadCustomMirrors()
	if len(m["npm"]) != 1 {
		t.Fatalf("expected 1 mirror after no-op delete: %+v", m["npm"])
	}

	// deleting the last mirror leaves an empty list
	DeleteCustomMirror("npm", Mirror{Name: "Two", URL: "https://two.example.com"})
	m = LoadCustomMirrors()
	if len(m["npm"]) != 0 {
		t.Fatalf("expected empty list: %+v", m["npm"])
	}
}

func TestToolsIncludeCustom(t *testing.T) {
	t.Setenv("MIRO_CONFIG_DIR", t.TempDir())
	SaveCustomMirror("cargo", Mirror{Name: "Corp", URL: "https://corp.example.com/index"})

	found := false
	for _, tl := range Tools() {
		if tl.Name == "cargo" {
			for _, mr := range tl.Mirrors {
				if mr.Name == "Corp" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("custom mirror not merged into Tools()")
	}
}
