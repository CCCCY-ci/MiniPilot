package automation

import (
	"errors"
	"fmt"
	"time"
)

// The IDE can return a window ID before the page tree is mounted.
// Retry observations only, never submit a second /auto request.
func AwaitPage(port int, end time.Time, check []string) (string, error) {
	var x *Client
	defer func() {
		if x != nil {
			x.c.Close()
		}
	}()
	last := errors.New("page not ready")
	for time.Now().Before(end) {
		attempt := time.Now().Add(min(time.Second*2, time.Until(end)))
		if x == nil {
			var err error
			x, err = Dial(port, attempt)
			if err != nil {
				last = err
			}
		}
		if x != nil {
			x.Reset(attempt)
			page, err := x.call("App.getCurrentPage", obj{})
			path, _ := page["path"].(string)
			if err == nil && page["pageId"] != nil && path != "" {
				var el obj
				el, err = x.call("Page.getElement", obj{"pageId": page["pageId"], "selector": "*"})
				if err == nil && el["elementId"] != nil {
					if len(check) == 0 {
						return path, nil
					}
					var matched bool
					matched, err = x.matches(check)
					if matched {
						return path, nil
					}
					if err == nil {
						last = fmt.Errorf("assert %s expectation not met", check[1])
					}
				}
			}
			if err != nil {
				last = err
			}
			if x.broken {
				x.c.Close()
				x = nil
			}
		}
		time.Sleep(max(0, min(200*time.Millisecond, time.Until(end))))
	}
	return "", fmt.Errorf("readiness timeout: %w", last)
}
