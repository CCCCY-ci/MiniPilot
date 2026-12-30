package fixture

import (
	"net/http/httptest"
	"sync"
	"testing"
)

const routeA = `{"url":"http://127.0.0.1:8080/search?kind=a","status":200,"body":1,"expect":1}`
const routeB = `{"url":"http://127.0.0.1:8080/search?cursor=2&kind=a","status":200,"body":2,"expect":8}`

func TestRouteValidation(t *testing.T) {
	for _, raw := range []string{
		"[]", "[" + routeA + "] {}", "[" + routeA + "," + routeA + "]",
		"[" + routeA + `,{"url":"http://127.0.0.1:8080/search?cursor=2","status":200,"body":[] }]`,
		"[" + routeA + `,{"url":"http://127.0.0.1:8081/a","status":200,"body":[] }]`,
		`[{"url":"http://127.0.0.1:8080/a","status":200,"body":[],"expect":-1}]`,
		`[{"url":"http://127.0.0.1:8080/a","status":200,"body":[],"typo":1}]`,
	} {
		if Validate([]string{"mock", "http", "routes", raw}) == nil {
			t.Fatal(raw)
		}
	}
}

func TestRouteVerification(t *testing.T) {
	for _, raw := range []string{"[" + routeA + "," + routeB + "]", "[" + routeB + "," + routeA + "]"} {
		set, err := parseRoutes(raw)
		if err != nil {
			t.Fatal(err)
		}
		f := &httpFixture{addr: set.addr}
		f.current.Store(set)
		x := &Batch{fixture: f}
		verify := func() error { return x.Apply([]string{"mock", "http", "verify"}, func(any) {}) }
		get := func(query, body string, code int) {
			w := httptest.NewRecorder()
			f.ServeHTTP(w, httptest.NewRequest("GET", "http://"+set.addr+"/search?"+query, nil))
			if w.Code != code || w.Body.String() != body {
				t.Errorf("got %d %q", w.Code, w.Body.String())
			}
		}
		get("kind=a", "1", 200)
		if verify() == nil {
			t.Fatal("missed second page")
		}
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); get("kind=a&cursor=2&limit=10", "2", 200) }()
		}
		wg.Wait()
		if err := verify(); err != nil {
			t.Fatal(err)
		}
		get("kind=a", "1", 200)
		if verify() == nil {
			t.Fatal("extra hit")
		}
	}
}

func TestUnmatchedRoute(t *testing.T) {
	set, err := parseRoutes("[" + routeA + "]")
	if err != nil {
		t.Fatal(err)
	}
	f := &httpFixture{addr: set.addr}
	f.current.Store(set)
	x := &Batch{fixture: f}
	for _, kind := range []string{"a", "b"} {
		f.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "http://"+set.addr+"/search?kind="+kind, nil))
	}
	if x.Apply([]string{"mock", "http", "verify"}, func(any) {}) == nil {
		t.Fatal("unmatched request")
	}
}
