package automation

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"minipilot/internal/fixture"
)

func validateEnvironment(a []string, batch bool) error {
	if a[0] == "mock" {
		if batch && len(a) >= 3 && a[1] == "http" {
			return fixture.Validate(a)
		}
		if batch && len(a) == 3 && a[1] == "network" {
			switch a[2] {
			case "none", "wifi", "2g", "3g", "4g", "5g", "unknown", "restore":
				return nil
			}
		}
		return errors.New("use mock network or mock http in a run batch")
	}
	if len(a) == 2 && a[1] == "keys" {
		return nil
	}
	if len(a) >= 3 && strings.TrimSpace(a[2]) != "" {
		if len(a) == 3 && (a[1] == "get" || a[1] == "remove") {
			return nil
		}
		if len(a) == 4 && a[1] == "set" && json.Valid([]byte(a[3])) {
			return nil
		}
	}
	return errors.New("storage keys | get KEY | set KEY JSON | remove KEY")
}

func (x *Client) storage(a []string) error {
	method := map[string]string{"keys": "getStorageInfoSync", "get": "getStorageSync", "set": "setStorageSync", "remove": "removeStorageSync"}[a[1]]
	args := []any{}
	if len(a) > 2 {
		args = append(args, a[2])
	}
	if len(a) > 3 {
		var value any
		if err := json.Unmarshal([]byte(a[3]), &value); err != nil {
			return err
		}
		args = append(args, value)
	}
	r, err := x.call("App.callWxMethod", obj{"method": method, "args": args})
	if err != nil {
		return err
	}
	if a[1] == "keys" || a[1] == "get" {
		x.emit(obj{"result": r["result"]})
	} else {
		x.emit(obj{"ok": true, "action": a[1]})
	}
	return nil
}

func (x *Client) networkMock(kind string) error {
	if kind == "restore" && !x.mocked {
		return errors.New("no network mock owned by this batch")
	}
	p := obj{"method": "getNetworkType"}
	if kind != "restore" {
		if x.mocked {
			return errors.New("restore current mock first")
		}
		if time.Until(x.deadline) < time.Second {
			return errors.New("insufficient time for mock")
		}
		p["result"] = obj{"networkType": kind}
		x.mocked = true
	}
	if _, err := x.call("App.mockWxMethod", p); err != nil {
		return err
	}
	x.mocked = kind != "restore"
	return nil
}

func (x *Client) CleanupMock() error {
	x.fixture.Close()
	if !x.mocked {
		return nil
	}
	if !x.broken && x.networkMock("restore") == nil {
		return nil
	}
	x.broken = true
	return errors.New("network mock restore unconfirmed; reload the test project before continuing")
}
