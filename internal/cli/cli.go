package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"minipilot/internal/automation"
	"minipilot/internal/buildinfo"
	"minipilot/internal/devtools"
	"minipilot/internal/installer"
	"minipilot/internal/report"
	"minipilot/internal/resources"
	"minipilot/internal/session"
	"minipilot/internal/visual"
)

func emit(v any) { enc := json.NewEncoder(os.Stdout); enc.SetEscapeHTML(false); enc.Encode(v) }
func run() (result error) {
	if len(os.Args) == 4 && os.Args[1] == "_serve" {
		port, e := strconv.Atoi(os.Args[2])
		idle, err := time.ParseDuration(os.Args[3])
		if e != nil || err != nil || port <= 0 || port > 65535 || idle <= 0 {
			return errors.New("invalid daemon parameters")
		}
		return session.Serve(port, idle)
	}
	port := flag.Int("port", 9420, "automation port")
	httpPort := flag.Int("ide", 0, "IDE HTTP port (auto on Windows)")
	timeout := flag.Duration("timeout", 20*time.Second, "total command timeout")
	usage := "MiniPilot — minipilot [flags] version | skill install/update/doctor [codex|claude|cursor] | doctor | open PROJECT | page | data | wait TARGET/--page PATH/--text TARGET TEXT/--gone SELECTOR/--stable/--network-idle | start | status | stop | snapshot [SELECTOR|--diff] | viewport TARGET | reveal TARGET | navigate /PATH | redirect /PATH | relaunch /PATH | tab /PATH | back | pages | system | click SELECTOR | fill SELECTOR TEXT | scroll SELECTOR Y | screenshot FILE | trace start/clear/stop | console [--follow] | errors | network [--failed] | assert page/exists/text/data/no-errors | run FILE"
	usage += " | launch | project [DIR] | compile PROJECT [assert page/exists/text/data ...] | close PROJECT"
	usage += " | tap X Y | longpress TARGET | swipe TARGET DIR | drag TARGET X1 Y1 X2 Y2 MS | style TARGET NAME | attr TARGET NAME | value TARGET | storage keys/get/set/remove | mock network TYPE (batch)"
	usage += " | device PROJECT [MODEL] | theme PROJECT dark/light | diff BASE.png CURRENT.png MARKED.png [MAX_PERCENT [IGNORE_TOP_PX]]"
	usage += " | mock http URL STATUS JSON [DELAY_MS] or URL drop or routes JSON or verify/restore (batch)"
	usage += " | [assert] layout [--inside CONTAINER] TARGET..."
	usage += " | annotate FILE.png [--inside CONTAINER] TARGET..."
	usage += " | capture RAW.png MARKED.png [--inside CONTAINER] TARGET..."
	usage += " | mcp [PROJECT]"
	usage += " | matrix PROJECT CASE.json OUTPUT_DIR MODEL [MODEL...]"
	usage += " | resources [--detail]"
	usage += " | snapshot --stable [--diff] | wait --data KEY JSON"
	flag.Usage = func() { fmt.Fprintln(os.Stderr, usage); flag.PrintDefaults() }
	direct := flag.Bool("direct", false, "bypass session")
	idle := flag.Duration("idle", 10*time.Minute, "daemon idle lifetime")
	output := flag.String("report", "", "run report file (.json or .md)")
	failureDir := flag.String("on-failure", "", "new evidence directory for failed run steps")
	flag.Parse()
	a := flag.Args()
	if (len(a) == 1 || len(a) == 2 && a[1] == "--detail") && a[0] == "resources" && *failureDir == "" && *output == "" {
		return resources.Print(len(a) == 2, emit)
	}
	if *failureDir != "" && (len(a) == 0 || a[0] != "run") {
		return errors.New("-on-failure requires run FILE")
	}
	if *output == "" && len(a) == 1 && a[0] == "version" {
		emit(obj{"version": buildinfo.Version, "os": runtime.GOOS, "arch": runtime.GOARCH})
		return nil
	}
	if *output == "" && len(a) > 0 && a[0] == "diff" {
		return visual.Diff(a, emit)
	}
	if *output == "" && len(a) > 0 && a[0] == "skill" {
		return installer.Command(a[1:], emit)
	}

	special := map[string]int{"start": 1, "status": 1, "stop": 1, "doctor": 1, "open": 2, "run": 2}
	if len(a) == 0 {
		return errors.New(usage)
	}
	if n, ok := special[a[0]]; ok && len(a) != n {
		return errors.New(usage)
	}
	if *output != "" && a[0] != "run" {
		return errors.New("-report requires run FILE")
	}
	if *timeout <= 0 || *port < 1 || *port > 65535 {
		return errors.New("invalid timeout or port")
	}
	switch a[0] {
	case "matrix":
		return runMatrix(a, *httpPort, *port, *timeout)
	case "mcp":
		if len(a) > 2 || *timeout > time.Hour {
			return errors.New("expected mcp [PROJECT] with timeout <= 1h")
		}
		s := &pilotMCP{port: *port, ide: *httpPort, timeout: *timeout}
		if len(a) == 2 {
			root, err := devtools.ProjectRoot(a[1], false)
			if err != nil {
				return err
			}
			s.project = root
		}
		return s.serve(os.Stdin, os.Stdout)
	case "device", "theme":
		data, err := devtools.Device(a, *timeout, *httpPort)
		if err == nil {
			emit(data)
		}
		return err
	case "doctor", "open", "launch", "project", "compile", "close":
		if err := validateIDE(a); err != nil {
			return err
		}
		return ide(*httpPort, a, *timeout, *port)
	}

	end := time.Now().Add(*timeout)
	if *idle <= 0 || *timeout > time.Hour {
		return errors.New("invalid idle or timeout")
	}
	if a[0] == "start" || a[0] == "stop" || a[0] == "status" {
		return session.Manage(*port, a[0], *idle, end, emit)
	}
	steps := [][]string{a}
	batch := a[0] == "run"
	if batch {
		var err error
		if steps, err = automation.ReadBatch(a[1]); err != nil {
			return err
		}
	}
	if err := automation.Validate(steps, batch); err != nil {
		return err
	}
	follow := a[0] == "console" && len(a) == 2
	if *direct && !batch && !follow && (a[0] == "trace" || a[0] == "console" || a[0] == "network" || a[0] == "errors") {
		return errors.New("use a session or a single run batch for diagnostics")
	}
	if err := checkOutputs(steps, *output, *failureDir); err != nil {
		return err
	}
	var rep *report.Run
	if *output != "" {
		var err error
		rep, err = report.Begin(*output, steps)
		if err != nil {
			return err
		}
		defer func() { result = errors.Join(result, rep.Finish(result)) }()
	}
	if !*direct && !follow {
		return session.Execute(*port, *idle, end, steps, batch, rep, *failureDir, emit)
	}
	x, err := automation.Dial(*port, end)
	if err != nil {
		return err
	}
	defer x.Close()
	return x.Execute(steps, batch, rep, *failureDir, emit)
}

func Main() {
	if err := run(); err != nil {
		json.NewEncoder(os.Stderr).Encode(obj{"error": err.Error()})
		os.Exit(1)
	}
}

type obj map[string]any

func fields(v any) obj { m, _ := v.(map[string]any); return m }
