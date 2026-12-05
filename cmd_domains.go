package main

import (
	"fmt"
	"strings"
)

type endpoint struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Scope    string `json:"scope"`
	Address  string `json:"address"`
	URL      string `json:"url"`
	Port     int    `json:"port"`
	Custom   bool   `json:"custom"`
	Verified *bool  `json:"verified"`
	State    string `json:"state"`
}

func (a *App) endpoints(svc string) ([]endpoint, error) {
	var out struct {
		Endpoints []endpoint `json:"endpoints"`
	}
	err := a.get("/services/"+esc(svc)+"/endpoints", &out)
	return out.Endpoints, err
}

// cmdDomains lists a service's endpoints and custom domains, or every service's in the environment.
func cmdDomains(env Env, args []string) int {
	return withTarget(env, func(a *App) error {
		var svcs []service
		if name := arg(args, 0); name != "" {
			s, err := a.service(name)
			if err != nil {
				return err
			}
			svcs = []service{s}
		} else {
			all, err := a.services()
			if err != nil {
				return err
			}
			svcs = all
		}
		type row struct {
			Service string `json:"service"`
			Svc     string `json:"svc"`
			endpoint
		}
		list := []row{}
		for _, s := range svcs {
			eps, err := a.endpoints(s.Svc)
			if err != nil {
				return err
			}
			for _, e := range eps {
				list = append(list, row{s.Name, s.Svc, e})
			}
		}
		if a.JSON {
			a.P.Result(map[string]any{"environment": a.env, "endpoints": list})
			return nil
		}
		if len(list) == 0 {
			a.say("No endpoints or domains yet. Add a domain with: dcloud domain add <service> <domain>")
			return nil
		}
		rows := [][]string{}
		for _, r := range list {
			kind := r.Type
			if r.Custom {
				kind = "custom"
			}
			rows = append(rows, []string{r.Service, r.Address, kind, fmt.Sprint(r.Port), dash(domainState(r.endpoint)), r.ID})
		}
		a.table([]string{"SERVICE", "ADDRESS", "TYPE", "PORT", "STATE", "ID"}, rows)
		return nil
	})
}

func domainState(e endpoint) string {
	if e.Custom && e.Verified != nil && !*e.Verified {
		return "unverified"
	}
	return e.State
}

// domainRecord is one DNS record a custom domain needs, and what the last check found.
type domainRecord struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Value   string `json:"value"`
	Purpose string `json:"purpose"`
	OK      *bool  `json:"ok"`
	Message string `json:"message"`
}

type customDomain struct {
	Dom     string         `json:"dom"`
	Domain  string         `json:"domain"`
	Status  string         `json:"status"`
	Reason  string         `json:"reason"`
	Message string         `json:"message"`
	Records []domainRecord `json:"records"`
}

// cmdDomain: add <service> <domain>, remove <domain>, verify <domain>.
func cmdDomain(env Env, args []string) int {
	sub := arg(args, 0)
	if !(sub == "add" && len(args) == 3 || (sub == "remove" || sub == "verify") && len(args) == 2) {
		return env.P.Refuse(refusal("usage", "usage: dcloud domain add <service> <domain> | remove <domain> | verify <domain>"))
	}
	return withTarget(env, func(a *App) error {
		if sub == "add" {
			svc, err := a.service(args[1])
			if err != nil {
				return err
			}
			var d customDomain
			if err := a.do("POST", "/services/"+esc(svc.Svc)+"/domains", map[string]any{"domain": hostname(args[2])}, &d); err != nil {
				return err
			}
			a.showDomain(d, fmt.Sprintf("Added %s to %s. Create these DNS records, then run dcloud domain verify %s:", d.Domain, svc.Name, d.Domain))
			return nil
		}
		host := hostname(args[1])
		svc, dom, err := a.findDomain(host)
		if err != nil {
			return err
		}
		if sub == "remove" {
			if err := a.confirm(fmt.Sprintf("Remove %s from %s? It stops answering at once.", host, svc.Name)); err != nil {
				return err
			}
			if err := a.do("DELETE", "/domains/"+esc(dom), nil, nil); err != nil {
				return err
			}
			if a.JSON {
				a.P.Result(map[string]any{"status": "removed", "dom": dom, "domain": host, "service": svc.Name})
			} else {
				a.say("Removed %s from %s. Delete its DNS records at your provider.", host, svc.Name)
			}
			return nil
		}
		var d customDomain
		if err := a.do("POST", "/domains/"+esc(dom)+"/verify", nil, &d); err != nil {
			return err
		}
		a.showDomain(d, fmt.Sprintf("%s: %s %s", d.Domain, d.Status, d.Message))
		return nil
	})
}

func (a *App) showDomain(d customDomain, title string) {
	if a.JSON {
		a.P.Result(d)
		return
	}
	a.say("%s", strings.TrimSpace(title))
	rows := [][]string{}
	for _, r := range d.Records {
		check := "-"
		if r.OK != nil {
			check = map[bool]string{true: "ok", false: "missing"}[*r.OK]
		}
		rows = append(rows, []string{r.Type, r.Name, r.Value, check})
	}
	if len(rows) > 0 {
		a.table([]string{"TYPE", "NAME", "VALUE", "CHECK"}, rows)
	}
}

// findDomain is the service and dom_ id of a custom domain of the environment, by hostname.
func (a *App) findDomain(host string) (service, string, error) {
	svcs, err := a.services()
	if err != nil {
		return service{}, "", err
	}
	for _, s := range svcs {
		eps, err := a.endpoints(s.Svc)
		if err != nil {
			return service{}, "", err
		}
		for _, e := range eps {
			if e.Custom && strings.EqualFold(hostname(e.Address), host) {
				return s, e.ID, nil
			}
		}
	}
	return service{}, "", a.refuse("domain_not_found", fmt.Sprintf("No custom domain %s in %s (dcloud domains lists them).", host, a.envNm))
}

// hostname drops a scheme, path, port and trailing dot, lower-cased, as the API stores a domain.
func hostname(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/:"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, ".")
}
