package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type fixtureRule struct {
	addr, path string
	query      url.Values
	status     int
	body       string
	delay      time.Duration
	hits       atomic.Int64
	expect     *int64
}
type httpFixture struct {
	done    chan struct{}
	addr    string
	server  *http.Server
	current atomic.Pointer[fixtureSet]
}

type fixtureSet struct {
	addr   string
	rules  []*fixtureRule
	misses atomic.Int64
	strict bool
}

func parseFixture(a []string) (*fixtureSet, error) {
	if len(a) == 3 && (a[2] == "restore" || a[2] == "verify") {
		return nil, nil
	}
	if len(a) == 4 && a[2] == "routes" {
		return parseRoutes(a[3])
	}
	r, err := parseRule(a)
	if err != nil {
		return nil, err
	}
	return &fixtureSet{addr: r.addr, rules: []*fixtureRule{r}}, nil
}

func parseRoutes(raw string) (*fixtureSet, error) {
	var specs []struct {
		URL    string          `json:"url"`
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
		Delay  int             `json:"delayMs"`
		Expect *int64          `json:"expect"`
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&specs) != nil || d.Decode(new(any)) != io.EOF || len(specs) < 1 || len(specs) > 64 {
		return nil, errors.New("expected JSON array of 1..64 HTTP routes")
	}
	set := &fixtureSet{strict: true}
	for i, s := range specs {
		r, err := parseRule([]string{"mock", "http", s.URL, strconv.Itoa(s.Status), string(s.Body), strconv.Itoa(s.Delay)})
		if err != nil {
			return nil, fmt.Errorf("route %d: %w", i+1, err)
		}
		if s.Expect != nil && *s.Expect < 0 {
			return nil, errors.New("negative HTTP hit count")
		}
		r.expect = s.Expect
		if i == 0 {
			set.addr = r.addr
		}
		if r.addr != set.addr {
			return nil, errors.New("HTTP routes require one port")
		}
		for j, prev := range set.rules {
			if prev.path == r.path && len(prev.query) == len(r.query) && overlap(prev.query, r.query) {
				return nil, fmt.Errorf("ambiguous HTTP routes %d and %d", j+1, i+1)
			}
		}
		set.rules = append(set.rules, r)
	}
	return set, nil
}

// Equal-specificity rules can both match unless a shared key disagrees.
func overlap(a, b url.Values) bool {
	for k, v := range a {
		if other, ok := b[k]; ok && other[0] != v[0] {
			return false
		}
	}
	return true
}

func parseRule(a []string) (*fixtureRule, error) {
	if len(a) != 5 && len(a) != 6 && !(len(a) == 4 && a[3] == "drop") {
		return nil, errors.New("mock http URL STATUS JSON [DELAY_MS] | URL drop | verify | restore")
	}
	u, err := url.Parse(a[2])
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || u.Fragment != "" || u.Path == "" {
		return nil, errors.New("expected http://127.0.0.1:PORT/path")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1024 || port > 65535 || strconv.Itoa(port) != u.Port() {
		return nil, errors.New("expected local port 1024..65535")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, errors.New("invalid query")
	}
	for _, v := range q {
		if len(v) != 1 {
			return nil, errors.New("duplicate query key")
		}
	}
	r := &fixtureRule{addr: u.Host, path: u.EscapedPath(), query: q}
	if len(a) == 4 {
		return r, nil
	}
	status, err := strconv.Atoi(a[3])
	if err != nil || status < 200 || status > 599 || status == 204 || status == 304 || !json.Valid([]byte(a[4])) {
		return nil, errors.New("expected HTTP status with JSON body")
	}
	r.status, r.body = status, a[4]
	if len(a) == 6 {
		ms, err := strconv.Atoi(a[5])
		if err != nil || ms < 0 || ms > 30000 {
			return nil, errors.New("delay must be 0..30000 ms")
		}
		r.delay = time.Duration(ms) * time.Millisecond
	}
	return r, nil
}

func (s *fixtureSet) match(path string, q url.Values) *fixtureRule {
	var best *fixtureRule
outer:
	for _, r := range s.rules {
		if path != r.path || best != nil && len(best.query) >= len(r.query) {
			continue
		}
		for key, v := range r.query {
			if len(q[key]) != 1 || q[key][0] != v[0] {
				continue outer
			}
		}
		best = r
	}
	return best
}

func (f *httpFixture) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	set := f.current.Load()
	if req.Method != "GET" || req.Host != f.addr {
		set.misses.Add(1)
		w.WriteHeader(404)
		return
	}
	q, err := url.ParseQuery(req.URL.RawQuery)
	if err != nil {
		set.misses.Add(1)
		w.WriteHeader(400)
		return
	}
	r := set.match(req.URL.EscapedPath(), q)
	if r == nil {
		set.misses.Add(1)
		w.WriteHeader(404)
		return
	}
	r.hits.Add(1)
	if r.status == 0 {
		panic(http.ErrAbortHandler)
	}
	if r.delay > 0 {
		timer := time.NewTimer(r.delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-req.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(r.status)
	_, _ = w.Write([]byte(r.body))
}

// Batch owns the HTTP mock for one run. Close it on every exit path.
type Batch struct{ fixture *httpFixture }

func (x *Batch) Active() bool   { return x.fixture != nil }
func Validate(a []string) error { _, err := parseFixture(a); return err }
func (x *Batch) Close() {
	if f := x.fixture; f != nil {
		_ = f.server.Close()
		<-f.done
		x.fixture = nil
	}
}

func (x *Batch) Apply(a []string, emit func(any)) error {
	rule, err := parseFixture(a)
	if err != nil {
		return err
	}
	f := x.fixture
	if rule == nil {
		if f == nil {
			return errors.New("no HTTP mock in this batch")
		}
		set := f.current.Load()
		result := map[string]any{"mock": "http", "action": a[2]}
		if a[2] == "restore" {
			x.Close()
		}
		var total int64
		counts := make([]int64, len(set.rules))
		for i, r := range set.rules {
			n := r.hits.Load()
			counts[i] = n
			total += n
			if a[2] == "verify" {
				if r.expect != nil && n != *r.expect {
					return fmt.Errorf("HTTP route %d: expected %d hits, got %d", i+1, *r.expect, n)
				}
				if r.expect == nil && n == 0 {
					return fmt.Errorf("HTTP route %d received no matching GET", i+1)
				}
			}
		}
		if set.strict {
			missed := set.misses.Load()
			if a[2] == "verify" && missed != 0 {
				return fmt.Errorf("HTTP mock received %d unmatched requests", missed)
			}
			result["routeHits"], result["unmatched"] = counts, missed
		}
		result["hits"] = total
		emit(result)
		return nil
	}
	if f == nil {
		ln, err := net.Listen("tcp4", rule.addr)
		if err != nil {
			return err
		}
		f = &httpFixture{addr: rule.addr}
		f.current.Store(rule)
		f.server = &http.Server{Handler: f, ReadTimeout: 3 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 3 * time.Second, MaxHeaderBytes: 32768}
		x.fixture = f
		f.done = make(chan struct{})
		go func() {
			defer close(f.done)
			_ = f.server.Serve(ln)
		}()
	} else {
		if f.addr != rule.addr {
			return errors.New("restore current HTTP mock before changing port")
		}
		f.current.Store(rule)
	}
	emit(map[string]any{"mock": "http", "active": true})
	return nil
}
