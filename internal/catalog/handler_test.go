package catalog_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/testdb"
)

// Fixed IDs from seed/dev.sql. Loading the real seed file also proves it still matches the schema.
const (
	burgerID = "01938a10-0000-7000-8000-000000000001"
	noodleID = "01938a10-0000-7000-8000-000000000002"
)

func TestCatalogAPI(t *testing.T) {
	pool := testdb.Start(t)
	loadSeed(t, pool)

	// A restaurant with no menu items, for the empty-menu case.
	const emptyID = "01938a10-0000-7000-8000-0000000000ff"
	if _, err := pool.Exec(context.Background(), `INSERT INTO catalog.restaurants (id, name) VALUES ($1, 'Empty Kitchen')`, emptyID); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	catalog.Register(mux, pool)
	get := func(t *testing.T, path string) (int, map[string]json.RawMessage) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", ct)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s: %v (body %q)", path, err, rec.Body)
		}
		return rec.Code, body
	}

	t.Run("lists restaurants sorted by name", func(t *testing.T) {
		code, body := get(t, "/restaurants")
		if code != http.StatusOK {
			t.Fatalf("status = %d, want 200", code)
		}
		var got []struct{ Name string }
		mustDecode(t, body["restaurants"], &got)
		want := []string{"Brigade Burger", "Empty Kitchen", "Expo Tacos", "Mise Noodle Bar"}
		if len(got) != len(want) {
			t.Fatalf("got %d restaurants, want %d", len(got), len(want))
		}
		for i := range want {
			if got[i].Name != want[i] {
				t.Errorf("restaurant %d = %q, want %q", i, got[i].Name, want[i])
			}
		}
	})

	t.Run("menu shows available items only, sorted, with prices in cents", func(t *testing.T) {
		code, body := get(t, "/restaurants/"+burgerID+"/menu")
		if code != http.StatusOK {
			t.Fatalf("status = %d, want 200", code)
		}
		var rest struct{ ID, Name string }
		mustDecode(t, body["restaurant"], &rest)
		if rest.ID != burgerID || rest.Name != "Brigade Burger" {
			t.Errorf("restaurant = %+v", rest)
		}
		var items []struct {
			Name       string
			PriceCents int64 `json:"price_cents"`
		}
		mustDecode(t, body["items"], &items)
		// Truffle Burger is unavailable, so it's hidden.
		if len(items) != 2 || items[0].Name != "Classic Burger" || items[0].PriceCents != 1150 || items[1].Name != "Fries" {
			t.Errorf("items = %+v", items)
		}
	})

	t.Run("menu of another restaurant doesn't leak items", func(t *testing.T) {
		_, body := get(t, "/restaurants/"+noodleID+"/menu")
		var items []struct{ Name string }
		mustDecode(t, body["items"], &items)
		if len(items) != 2 || items[0].Name != "Gyoza" {
			t.Errorf("items = %+v", items)
		}
	})

	t.Run("empty menu is an empty list, not null", func(t *testing.T) {
		code, body := get(t, "/restaurants/"+emptyID+"/menu")
		if code != http.StatusOK {
			t.Fatalf("status = %d, want 200", code)
		}
		if got := string(body["items"]); got != "[]" {
			t.Errorf("items = %s, want []", got)
		}
	})

	t.Run("unknown restaurant is 404", func(t *testing.T) {
		code, _ := get(t, "/restaurants/01938a10-0000-7000-8000-00000000dead/menu")
		if code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", code)
		}
	})

	t.Run("malformed id is 400", func(t *testing.T) {
		code, _ := get(t, "/restaurants/not-a-uuid/menu")
		if code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", code)
		}
	})
}

func loadSeed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	sql, err := os.ReadFile(filepath.Join(testdb.RepoRoot(t), "seed", "dev.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// No arguments, so pgx uses the simple protocol, which runs a multi-statement script.
	if _, err := pool.Exec(context.Background(), string(sql)); err != nil {
		t.Fatalf("load seed: %v", err)
	}
}

func mustDecode(t *testing.T, raw json.RawMessage, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
}
