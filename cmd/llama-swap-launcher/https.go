package main

// HTTPS with the user's own certificate and key (TODO item 35): the
// Settings dialog's side of it. The app's requests to llama-swap over HTTPS
// are in app.go (baseURL, clientFor), its start in spec.

import (
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/alron/llama-swap-mac-launcher/internal/certs"
	"github.com/alron/llama-swap-mac-launcher/internal/control"
	"github.com/alron/llama-swap-mac-launcher/internal/localca"
	"github.com/alron/llama-swap-mac-launcher/internal/macos"
	"github.com/alron/llama-swap-mac-launcher/internal/prefs"
	"github.com/alron/llama-swap-mac-launcher/internal/supervisor"
)

// httpsError is a problem with HTTPS, so the dialog comes back on the
// Security tab.
type httpsError struct{ error }

// The port when the field is empty, as llama-swap's own defaults: 8443
// with HTTPS, 8080 without. The dialog switches one to the other as HTTPS
// is ticked, leaving any other port alone.
const (
	defaultPort      = "8080"
	defaultHTTPSPort = "8443"
)

// splitListen shows a listen address as the General tab's two fields. An
// unset one is two empty fields, which show the defaults; an empty host,
// every interface for llama-swap, shows as 0.0.0.0.
func splitListen(listen string) (host, port string) {
	if listen == "" {
		return "", ""
	}
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen, "" // shown as it is, so Save says what's wrong with it
	}
	if host == "" {
		host = "0.0.0.0"
	}
	return host, port
}

// joinListen makes the two fields one listen address again: unset when
// both are empty, so a Save without a change writes nothing new, with the
// defaults for the one left empty.
func joinListen(host, port string, https bool) string {
	host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(host), "["), "]")
	port = strings.TrimSpace(port)
	if host == "" && port == "" {
		return ""
	}
	if host == "" {
		host, _, _ = net.SplitHostPort(prefs.DefaultListen)
	}
	if port == "" {
		port = defaultPort
		if https {
			port = defaultHTTPSPort
		}
	}
	return net.JoinHostPort(host, port)
}

// httpsFrom reads the HTTPS section, and checks the files as llama-swap
// will when it starts, while the user is there to choose others.
func httpsFrom(f macos.PreferencesForm) (prefs.HTTPS, error) {
	h := prefs.HTTPS{On: f.HTTPS, MadeByApp: f.HTTPSMadeByApp, Certificate: strings.TrimSpace(f.HTTPSCertificate),
		Key: strings.TrimSpace(f.HTTPSKey), LinkHost: strings.TrimSpace(f.HTTPSLinkHost)}
	if h.On && h.MadeByApp && teamID == "" {
		return h, httpsError{fmt.Errorf("HTTPS: %w; choose your own certificate", macos.ErrEnclaveUnavailable)}
	}
	if !h.On || h.MadeByApp || h.Certificate == "" || h.Key == "" {
		return h, nil // prefs.Validate says what's missing
	}
	if _, err := certs.Load(prefs.ExpandHome(h.Certificate), prefs.ExpandHome(h.Key), time.Now()); err != nil {
		return h, httpsError{fmt.Errorf("HTTPS: %w", err)}
	}
	return h, nil
}

// httpsStatus is the HTTPS part of llsl status: the certificate the running
// llama-swap serves, and where to reach it. It's nil over plain HTTP.
func httpsStatus(p prefs.Prefs, st supervisor.Status) *control.HTTPS {
	if !st.HTTPS() {
		return nil
	}
	cert, err := x509.ParseCertificate(st.Certificate)
	if err != nil {
		return nil
	}
	return &control.HTTPS{Names: certs.Info{Leaf: cert}.Names(), Expires: cert.NotAfter,
		URL: strings.TrimSuffix(uiURL(p, st), "/ui"), MadeByApp: p.HTTPS.MadeByApp}
}

// describeHTTPSForDiagnostics is the diagnostics summary's HTTPS line: off,
// or the files and what the running llama-swap serves; for the certificate
// the app makes, its authority from store, and whether this Mac trusts it.
// The key's path is shown, never its contents.
func describeHTTPSForDiagnostics(p prefs.Prefs, st supervisor.Status, store localca.Store) string {
	if !p.HTTPS.On {
		return "off"
	}
	out := fmt.Sprintf("on, certificate %s, key %s", p.CertificatePath(), p.KeyPath())
	if p.HTTPS.MadeByApp { // TODO item 95
		out = "on, made by the app (beta), in " + store.Dir
		if ca, _, err := store.Authority(); err != nil {
			out += "; authority: " + err.Error()
		} else {
			out += fmt.Sprintf("; authority %q until %s, trusted on this Mac: %v", ca.Subject.CommonName,
				ca.NotAfter.Format("2006-01-02"), macos.AuthorityTrusted(store.AuthorityPath()))
		}
		if h := httpsStatus(p, st); h != nil {
			out += fmt.Sprintf("; serving %s, valid until %s, at %s", strings.Join(h.Names, ", "), h.Expires.Format("2006-01-02"), h.URL)
		}
		return out
	}
	if h := httpsStatus(p, st); h != nil {
		out += fmt.Sprintf("; serving %s, valid until %s, at %s", strings.Join(h.Names, ", "), h.Expires.Format("2006-01-02"), h.URL)
	} else if info, err := certs.Load(p.CertificatePath(), p.KeyPath(), time.Now()); err != nil {
		out += "; " + err.Error()
	} else {
		out += fmt.Sprintf("; %s, chain of %d, valid until %s", strings.Join(info.Names(), ", "), info.Chain, info.Leaf.NotAfter.Format("2006-01-02"))
	}
	return out
}

// describeHTTPS answers the HTTPS section, for the certificate the app
// makes (describeMade) or the user's own files.
func (a *app) describeHTTPS(q macos.HTTPSQuery) macos.HTTPSReport {
	if q.MadeByApp {
		return a.describeMade(q, time.Now())
	}
	return describeHTTPS(q)
}

// describeMade is the HTTPS section's status line for the certificate the
// app makes (TODO item 95, beta): whether it can be served at that
// address, what it's for and until when, or that it's made when
// llama-swap starts with it; the link; and whether this Mac trusts its
// authority, whose file it gives for Export and Trust on This Mac.
func (a *app) describeMade(q macos.HTTPSQuery, now time.Time) macos.HTTPSReport {
	listen := joinListen(q.ListenHost, q.ListenPort, q.On)
	if listen == "" {
		listen = prefs.DefaultListen
	}
	host, port, _ := net.SplitHostPort(listen)
	r := macos.HTTPSReport{Usable: prefs.LoopbackOnly(listen) || prefs.Wildcard(listen)}
	var lines []string
	if !r.Usable {
		lines = append(lines, "A certificate the app makes names this Mac's local names, not "+host+": listen on 127.0.0.1, "+
			"or on 0.0.0.0 to be reached as this Mac's name.local (the General tab).")
		r.Problem = q.On
	}
	if teamID == "" {
		lines = append(lines, "This build can't make certificates: it isn't signed with the app's provisioning profile.")
		r.Problem = q.On
	}
	dns, _ := localca.Names(macos.LocalHostName())
	link := "localhost"
	if !prefs.LoopbackOnly(listen) && len(dns) > 1 {
		link = dns[1]
	}
	r.Placeholder = link
	if l := strings.TrimSpace(q.LinkHost); l != "" {
		link = l
	}
	store := a.certStore()
	certPEM, keyPEM, _ := store.Leaf()
	ca, _, caErr := store.Authority()
	names := strings.Join(dns, ", ") + ", 127.0.0.1, ::1"
	switch {
	case caErr != nil || certPEM == nil:
		lines = append(lines, names+": made when llama-swap starts with it, its authority's key kept in the Secure Enclave.")
	default:
		line := names + ": the app is making the next one"
		if leaf, err := x509.ParseCertificate(localca.LeafDER(certPEM)); err == nil {
			line = names + ", until " + leaf.NotAfter.Local().Format("2 January 2006") + ", renewed 30 days before."
		}
		if why := localca.Renewal(certPEM, keyPEM, ca, macos.LocalHostName(), now); why != "" {
			line = names + ": the app is making the next one, as " + why + "."
		}
		lines = append(lines, line)
	}
	if caErr == nil {
		r.Authority = store.AuthorityPath()
		r.Trusted = macos.AuthorityTrusted(r.Authority)
		if r.Trusted {
			lines = append(lines, "This Mac trusts its authority, "+ca.Subject.CommonName+", for websites.")
		} else {
			lines = append(lines, "This Mac doesn't trust its authority yet, so its browsers warn: Trust on This Mac.")
		}
	}
	if q.On && r.Usable {
		lines = append(lines, "Open llama-swap UI: https://"+net.JoinHostPort(link, port)+"/ui")
	}
	if l := strings.TrimSpace(q.LinkHost); l != "" && l != "localhost" && !slices.Contains(dns, strings.ToLower(l)) {
		lines = append(lines, "The certificate doesn't name "+l+", so browsers will warn there.")
	}
	r.Status = strings.Join(lines, "\n")
	return r
}

// describeHTTPS is the HTTPS section's status line, as its fields change:
// whether HTTPS can be on at that address, what the files hold, the link
// Open llama-swap UI will use, and what's worth a second look.
func describeHTTPS(q macos.HTTPSQuery) macos.HTTPSReport {
	listen := joinListen(q.ListenHost, q.ListenPort, q.On)
	if listen == "" {
		listen = prefs.DefaultListen
	}
	host, port, _ := net.SplitHostPort(listen)
	r := macos.HTTPSReport{Usable: !prefs.LoopbackOnly(listen), Placeholder: "From the certificate"}
	var lines []string
	if !r.Usable {
		lines = append(lines, "Needs llama-swap to listen beyond this Mac, on 0.0.0.0 or this Mac's address on the network "+
			"(the General tab): a certificate can't name "+host+".")
		r.Problem = q.On
	}
	certPath, keyPath := prefs.ExpandHome(strings.TrimSpace(q.Certificate)), prefs.ExpandHome(strings.TrimSpace(q.Key))
	switch info, err := certs.Load(certPath, keyPath, time.Now()); {
	case certPath == "" || keyPath == "":
		if q.On && r.Usable {
			lines = append(lines, "Choose the certificate, best a bundle with its authority's intermediates, and its private key.")
		}
	case err != nil:
		lines = append(lines, sentence(err.Error())+".")
		r.Problem = r.Problem || q.On
	default:
		hostname, _ := os.Hostname()
		auto := info.LinkHost(hostname)
		if auto != "" {
			r.Placeholder = auto
		}
		link := strings.TrimSpace(q.LinkHost)
		if link == "" {
			link = auto
		}
		lines = append(lines, fmt.Sprintf("%s, from %s, valid until %s.", strings.Join(info.Names(), ", "), info.Issuer(),
			info.Leaf.NotAfter.Local().Format("2 January 2006")))
		if q.On && r.Usable && link != "" {
			lines = append(lines, "Open llama-swap UI: https://"+net.JoinHostPort(link, port)+"/ui")
		}
		lines = append(lines, info.Warnings(link)...)
	}
	r.Status = strings.Join(lines, "\n")
	return r
}
