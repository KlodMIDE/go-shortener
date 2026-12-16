package storage_test

import (
	"fmt"
	"sync"
	"testing"

	"shortener/internal/storage"
)

func TestRepeatedURLAndSnapshot(t *testing.T) {
	m := storage.NewMemory()
	const original = "https://example.com/same"
	first := m.Add("alice", original)
	second := m.Add("alice", original)
	if first == second {
		t.Fatal("повторная запись должна получить новый ID")
	}
	links := m.ByUser("alice")
	if len(links) != 2 || links[0].ID != first || links[1].ID != second {
		t.Fatalf("нарушен порядок записей: %v", links)
	}
	links[0].OriginalURL = "изменено"
	if got := m.ByUser("alice")[0].OriginalURL; got != original {
		t.Errorf("изменение копии повлияло на хранилище: %q", got)
	}
}

func TestConcurrentAccess(t *testing.T) {
	m := storage.NewMemory()
	const users, perUser = 8, 50
	var wg sync.WaitGroup
	for i := 0; i < users; i++ {
		user := fmt.Sprintf("user%d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perUser; j++ {
				original := fmt.Sprintf("https://example.com/%s/%d", user, j)
				id := m.Add(user, original)
				if got, ok := m.Lookup(id); !ok || got != original {
					t.Errorf("по ID %q получено %q, ожидалось %q", id, got, original)
				}
			}
		}()
	}
	wg.Wait()

	seen := make(map[string]bool)
	for i := 0; i < users; i++ {
		user := fmt.Sprintf("user%d", i)
		links := m.ByUser(user)
		if len(links) != perUser {
			t.Errorf("%s получил %d записей, ожидалось %d", user, len(links), perUser)
		}
		for _, link := range links {
			if seen[link.ID] || link.ID == "" {
				t.Errorf("пустой или повторяющийся ID %q", link.ID)
			}
			seen[link.ID] = true
		}
	}
}
