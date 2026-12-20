package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/alron/llama-swap-mac-launcher/internal/localca"
)

// ca prints the certificate of the local authority the app makes
// llama-swap's HTTPS certificate with (TODO item 95, beta), in PEM, for
// other devices and browsers to trust: llsl ca > authority.pem. It reads
// the app's file, so it works while the app isn't running. The certificate
// is public: it holds no key, which stays in the Secure Enclave.
func (c *cli) ca(args []string) int {
	flags := c.flags("ca")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		return exitUsage
	}
	path := localca.Store{Dir: c.paths.CertificateDir()}.AuthorityPath()
	data, err := os.ReadFile(path) // #nosec G304 -- the app's own file, from its bundle ID
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fmt.Fprintln(c.stderr, "llsl: the app hasn't made a certificate authority yet. It makes one when llama-swap starts "+
			"with HTTPS on and Made by the app (beta) chosen, in Settings… → Security")
		return exitFailed
	case err != nil:
		fmt.Fprintln(c.stderr, "llsl:", err)
		return exitFailed
	}
	_, _ = c.stdout.Write(data) // nothing to do if stdout is gone
	return exitOK
}
