package automation

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func ConnectDevice(ctx context.Context, port int, name, expectedModel string) (*Client, float64, error) {
	end, _ := ctx.Deadline()
	last := errors.New("simulator unavailable")
	for ctx.Err() == nil && time.Until(end) > 150*time.Millisecond {
		x, err := Dial(port, minTime(end, time.Now().Add(2*time.Second)))
		if err == nil {
			page, e := x.call("App.getCurrentPage", obj{})
			if e == nil && page["pageId"] != nil {
				info, e := x.call("App.callWxMethod", obj{"method": "getSystemInfoSync", "args": []any{}})
				if e == nil {
					sys := fields(info["result"])
					model, _ := sys["model"].(string)
					width, _ := sys["windowWidth"].(float64)
					if (model == expectedModel || model == name) && width > 0 {
						x.Reset(end)
						return x, width, nil
					}
					last = fmt.Errorf("observed model %q", model)
				} else {
					last = e
				}
			} else if e != nil {
				last = e
			}
			x.c.Close()
		} else {
			last = err
		}
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
		}
	}
	return nil, 0, fmt.Errorf("could not verify %s: %w", name, errors.Join(last, ctx.Err()))
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
