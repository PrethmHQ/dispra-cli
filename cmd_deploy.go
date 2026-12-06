package main

import (
	"flag"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// deployFlags: deploy (build the latest commit; for a service deployed from a dcloud.yaml folder, upload the folder and build it), redeploy
// (the live build again), rollback (an earlier deployment; default the one before the live one). --wait follows the deployment until it ends.
func deployFlags(action string) func(*flag.FlagSet) func(Env, []string) int {
	return func(fs *flag.FlagSet) func(Env, []string) int {
		wait := fs.Bool("wait", false, "wait until the deployment ends (exit 1 if it fails)")
		var path *string
		if action == "deploy" {
			path = fs.String("path", "", "the folder to upload (default: the service's source.path in dcloud.yaml, else the current folder)")
		}
		return func(env Env, args []string) int {
			return withTarget(env, func(a *App) error {
				svc, err := a.service(arg(args, 0))
				if err != nil {
					return err
				}
				body := map[string]any{"action": action}
				if action == "deploy" {
					ref, err := a.folderDeploy(svc, *path)
					if err != nil {
						return err
					}
					if ref != "" {
						body["upload_ref"] = ref
					}
				}
				if action == "rollback" {
					to := arg(args, 1)
					if to == "" {
						if to, err = a.previousDeployment(svc); err != nil {
							return err
						}
					}
					body["rollback_to_dep"] = to
				}
				var out struct {
					Dep    string `json:"dep"`
					Status string `json:"status"`
				}
				if err := a.do("POST", "/services/"+esc(svc.Svc)+"/deployments", body, &out); err != nil {
					return err
				}
				if a.JSON && !*wait {
					a.P.Result(map[string]any{"status": "ok", "service": svc.Name, "svc": svc.Svc, "dep": out.Dep})
					return nil
				}
				a.say("%s: %s started (%s).", svc.Name, action, out.Dep)
				if !*wait {
					a.say("Follow it with: dcloud logs %s --build %s", svc.Name, out.Dep)
					return nil
				}
				return a.waitDeployment(svc, out.Dep)
			})
		}
	}
}

func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

type deployment struct {
	Dep        string `json:"dep"`
	State      string `json:"state"`
	Branch     string `json:"branch"`
	SHA        string `json:"sha"`
	Trigger    string `json:"trigger"`
	CreatedAt  int64  `json:"created_at"`
	FinishedAt int64  `json:"finished_at"`
	ErrorCode  string `json:"error_code"`
}

func (a *App) deployments(svc service) ([]deployment, error) {
	var out struct {
		Deployments []deployment `json:"deployments"`
	}
	err := a.get("/services/"+esc(svc.Svc)+"/deployments", &out)
	return out.Deployments, err
}

// previousDeployment is the newest deployment that went live before the live one.
func (a *App) previousDeployment(svc service) (string, error) {
	deps, err := a.deployments(svc)
	if err != nil {
		return "", err
	}
	seenLive := false
	for _, d := range deps { // newest first
		if d.Dep == svc.Dep {
			seenLive = true
			continue
		}
		if seenLive && (d.State == "superseded" || d.State == "live") {
			return d.Dep, nil
		}
	}
	return "", a.refuse("nothing_to_roll_back_to", svc.Name+" has no earlier deployment that went live: name one with dcloud rollback "+svc.Name+" dep_...")
}

var finalStates = map[string]bool{"live": true, "failed": true, "superseded": true, "rolled_back": true, "cancelled": true}

// waitDeployment polls the deployment until it ends: live is success, anything else a failure.
func (a *App) waitDeployment(svc service, dep string) error {
	last := ""
	for {
		var d deployment
		if err := a.get("/services/"+esc(svc.Svc)+"/deployments/"+esc(dep), &d); err != nil {
			return err
		}
		if d.State != last {
			a.say("%s: %s", dep, d.State)
			last = d.State
		}
		if finalStates[d.State] {
			if a.JSON {
				a.P.Result(map[string]any{"status": map[bool]string{true: "ok", false: "failed"}[d.State == "live"], "service": svc.Name, "dep": dep, "state": d.State, "error_code": d.ErrorCode})
			}
			if d.State != "live" {
				if !a.JSON {
					a.P.Info("The deployment ended %s %s. Read its build log: dcloud logs %s --build %s", d.State, d.ErrorCode, svc.Name, dep)
				}
				return fail(1)
			}
			return nil
		}
		select {
		case <-a.ctx.Done():
			return a.apiFail(a.ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}

// lifecycleFlags: restart, stop, start (no build).
func lifecycleFlags(action string) func(*flag.FlagSet) func(Env, []string) int {
	return func(fs *flag.FlagSet) func(Env, []string) int {
		return func(env Env, args []string) int {
			return withTarget(env, func(a *App) error {
				svc, err := a.service(arg(args, 0))
				if err != nil {
					return err
				}
				if action == "stop" {
					if err := a.confirm(fmt.Sprintf("Stop %s in %s? It stays stopped until you start it.", svc.Name, a.envNm)); err != nil {
						return err
					}
				}
				var out map[string]any
				if err := a.do("POST", "/services/"+esc(svc.Svc)+"/"+action, nil, &out); err != nil {
					return err
				}
				if a.JSON {
					out["service"] = svc.Name
					a.P.Result(out)
					return nil
				}
				switch action {
				case "restart":
					a.say("%s is restarting.", svc.Name)
				case "stop":
					a.say("%s is stopped. Start it with: dcloud start %s", svc.Name, svc.Name)
				default:
					a.say("%s is starting.", svc.Name)
				}
				return nil
			})
		}
	}
}

// scaleFlags changes a service's size per replica and its replicas: one settings change, applied as cloud-core applies it (CPU, memory and
// replicas at the next deployment unless it says now; raising disk applies at once).
func scaleFlags(fs *flag.FlagSet) func(Env, []string) int {
	cpu := fs.String("cpu", "", "CPU per replica: 0.5, 1, 500m")
	mem := fs.String("memory", "", "memory per replica: 512Mi, 1Gi")
	disk := fs.String("disk", "", "temporary disk per replica, whole Gi: 2Gi")
	replicas := fs.Int("replicas", 0, "replicas in the project's region (1 to 10)")
	redeploy := fs.Bool("redeploy", false, "deploy now so the new size applies")
	return func(env Env, args []string) int {
		return withTarget(env, func(a *App) error {
			svc, err := a.service(arg(args, 0))
			if err != nil {
				return err
			}
			var set struct {
				Generation int `json:"generation"`
			}
			if err := a.get("/services/"+esc(svc.Svc)+"/settings", &set); err != nil {
				return err
			}
			body := map[string]any{"base_generation": set.Generation}
			if *cpu != "" {
				m, ok := millicores(*cpu)
				if !ok {
					return a.refuse("invalid_cpu", "CPU is a number of cores (0.5, 1) or millicores (500m).")
				}
				body["cpu_millis"] = m
			}
			for _, x := range []struct {
				v, key, what string
			}{{*mem, "memory_mb", "Memory"}, {*disk, "disk_mb", "Disk"}} {
				if x.v == "" {
					continue
				}
				mb, ok := mebibytes(x.v)
				if !ok {
					return a.refuse("invalid_size", x.what+" is a size with a unit, like 512Mi or 2Gi.")
				}
				body[x.key] = mb
			}
			if *replicas != 0 {
				body["replicas"] = *replicas
			}
			if len(body) == 1 {
				return a.refuse("usage", "Give --cpu, --memory, --disk or --replicas.")
			}
			if *redeploy {
				body["redeploy"] = 1
			}
			var out map[string]any
			if err := a.do("PATCH", "/services/"+esc(svc.Svc)+"/settings", body, &out); err != nil {
				return err
			}
			if a.JSON {
				out["service"] = svc.Name
				a.P.Result(out)
				return nil
			}
			switch out["apply"] {
			case "needs_redeploy":
				a.say("%s: saved. It applies at the next deployment (dcloud redeploy %s).", svc.Name, svc.Name)
			case "deploy_started":
				a.say("%s: saved, deploying (%v).", svc.Name, out["dep"])
			default:
				a.say("%s: applied.", svc.Name)
			}
			return nil
		})
	}
}

func millicores(s string) (int, bool) {
	if strings.HasSuffix(s, "m") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "m"))
		return n, err == nil && n > 0
	}
	f, err := strconv.ParseFloat(s, 64)
	return int(f*1000 + 0.5), err == nil && f > 0
}

func mebibytes(s string) (int, bool) {
	mult := 1.0
	for _, u := range []struct {
		suf string
		m   float64
	}{{"Gi", 1024}, {"GB", 1024}, {"G", 1024}, {"Mi", 1}, {"MB", 1}, {"M", 1}} {
		if strings.HasSuffix(s, u.suf) {
			s, mult = strings.TrimSuffix(s, u.suf), u.m
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	return int(f*mult + 0.5), err == nil && f > 0
}
