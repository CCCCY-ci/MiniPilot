"""Read-only Windows simulator soak test. Run with an idle MiniPilot session."""
import argparse
import json
import math
from pathlib import Path
import subprocess
import sys
import time

def adjust_pause(samples, threshold, pause):
    """Use three full intervals. Ignore partial final samples and isolated spikes."""
    window = samples[-4:]
    if not threshold or len(window) < 4 or window[-1]["elapsed"]-window[0]["elapsed"] < 15:
        return pause
    values = [s["ide"]["privateKiB"] for s in window]
    growth = values[-1] - values[0]
    if growth >= threshold*1024 and all(a < b for a,b in zip(values,values[1:])):
        return 500
    if growth <= 0:
        return 0
    return pause

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("page", help="expected page path, e.g. pages/index")
    parser.add_argument("report", type=Path)
    bundled = Path(__file__).resolve().parent.parent / "minipilot" / "bin" / "minipilot.exe"
    parser.add_argument("--exe", type=Path, default=bundled if bundled.exists() else Path("minipilot.exe"))
    parser.add_argument("--port", type=int, default=9420)
    parser.add_argument("--seconds", type=int, default=180)
    parser.add_argument("--growth-mib", type=int, default=64,
                        help="slow down on sustained IDE growth over three intervals (0 disables)")
    parser.add_argument("--ide-limit-mib", type=int, help="stop this test above the combined IDE private-memory limit")
    parser.add_argument("--pilot-limit-mib", type=int, help="stop this test above the daemon private-memory limit")
    args = parser.parse_args()
    if not 1 <= args.seconds <= 86400:
        parser.error("seconds must be 1..86400")
    if args.growth_mib < 0:
        parser.error("growth threshold must be nonnegative")
    if any(n is not None and n < 1 for n in (args.ide_limit_mib, args.pilot_limit_mib)):
        parser.error("memory limits must be positive")
    def run(*step):
        p = subprocess.run([str(args.exe.resolve()), "-port", str(args.port),
                            "-timeout", "8s", *step], capture_output=True, timeout=12)
        if p.returncode:
            raise RuntimeError(f"{step[0]} failed with exit code {p.returncode}")
        return json.loads(p.stdout)

    if run("status")["running"]:
        raise RuntimeError("use an idle port without an existing MiniPilot daemon")
    report = {"status":"failed","rounds":0,"samples":[],"growthMiB":args.growth_mib,"events":[]}
    with args.report.open("x", encoding="utf-8") as f:
        samples = report["samples"]
        durations = []
        pid = None
        try:
            pid = run("start")["pid"]
            start = time.monotonic()
            pause = 0
            def sample():
                nonlocal pause
                metrics = run("resources")
                proc = next((p for p in metrics["minipilot"] if p["pid"] == pid), None)
                if proc is None:
                    raise RuntimeError("missing minipilot.exe session process")
                state = run("status")
                if state["pid"] != pid:
                    raise RuntimeError("session changed")
                samples.append(dict(elapsed=round(time.monotonic()-start, 2),
                                    rounds=len(durations), pilot=proc, ide=metrics["ide"],
                                    connections=state["connections"], recoveries=state["recoveries"],
                                    rpcCalls=state.get("rpcCalls"), pauseMs=pause))
                for name, row, limit in (("ide", metrics["ide"], args.ide_limit_mib),
                                         ("pilot", proc, args.pilot_limit_mib)):
                    if limit is not None and row["privateKiB"] > 1024 * limit:
                        report["limitExceeded"] = dict(process=name, limitMiB=limit)
                        raise RuntimeError(f"{name} memory limit exceeded, stopping test")
                if time.monotonic()-start >= args.seconds:
                    return
                new_pause = adjust_pause(samples,args.growth_mib,pause)
                if new_pause != pause:
                    pause = new_pause
                    event = dict(event="throttle" if pause else "resume",pauseMs=pause,
                                 elapsed=samples[-1]["elapsed"],idePrivateKiB=metrics["ide"]["privateKiB"])
                    report["events"].append(event)
                    print(json.dumps(event),file=sys.stderr,flush=True)
            sample()
            while time.monotonic()-start < args.seconds:
                begin = time.monotonic()
                if run("page").get("path") != args.page:
                    raise RuntimeError("page changed")
                if not run("snapshot","--diff").get("page"):
                    raise RuntimeError("missing snapshot")
                if not run("system").get("windowWidth"):
                    raise RuntimeError("missing viewport")
                durations.append(round((time.monotonic()-begin)*1000, 2))
                if time.monotonic()-start-samples[-1]["elapsed"] >= 5:
                    sample()
                if pause:
                    time.sleep(min(pause/1000,max(0,args.seconds-(time.monotonic()-start))))
            sample()
            report["status"] = "passed"
        finally:
            report["rounds"] = len(durations)
            if durations:
                report["p95RoundMs"] = sorted(durations)[math.ceil(len(durations)*.95)-1]
            json.dump(report, f, indent=2)
            if pid and run("status").get("pid") == pid:
                run("stop")
    print(report["status"],report["rounds"],"rounds",len(samples),"samples")

if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, OSError, subprocess.TimeoutExpired) as err:
        print(str(err), file=sys.stderr)
        sys.exit(1)
