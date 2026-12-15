package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/root462/NovaDesk/internal/gateway"
	"github.com/root462/NovaDesk/internal/mtls"
	"github.com/root462/NovaDesk/internal/settings"
)

const httpsUsage = `usage: novadesk https [on|off|trust|untrust|import <cert.pem> [<key.pem>…]|remove|ca [--out <folder>]]
  novadesk's gateway, and novadesk web's page, answer at https:// too: apps on this
  computer at https://localhost:<port>, other computers at this computer's address
  (zhangly1 and eachg0 on X). This computer, and a WSL distro's agent, may still
  call plain http://.
    novadesk https              whether it is on, the addresses, the certificate served
                              and novadesk's CA
    novadesk https on|off       serve https://, or plain http:// alone again
    novadesk https trust        have this computer trust https://localhost: makes novadesk's
                              local CA (it signs only for localhost, this computer's name
                              and private addresses) and adds it to the system's trusted
                              certificates, behind the system's own prompt: the login
                              keychain on macOS, the user's Root store on Windows, the
                              system's anchors on Linux (pkexec, or the sudo command
                              printed). Node apps such as Claude Code also take
                              NODE_EXTRA_CA_CERTS=<the file printed>
    novadesk https untrust      take it back out, and delete the local CA and its key
    novadesk https import <files>  serve your own certificate (its chain after it) and key,
                              PEM, in one file or several; kept in novadesk's folder
    novadesk https remove       back to a certificate novadesk's own CA signs for this
                              computer's names and addresses
    novadesk https ca           save novadesk's CA as novadesk-ca.crt in Downloads (or --out)
  Without a certificate of your own, each computer that calls novadesk trusts its CA once.
  Get it from Settings, or on that computer from https://<this computer>:<port>/novadesk-ca.crt
  (check its SHA-256 against the one novadesk https prints), then:
    macOS    sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain novadesk-ca.crt
    Windows  certutil -addstore -f Root novadesk-ca.crt   (as administrator)
    Linux    sudo cp novadesk-ca.crt /usr/local/share/ca-certificates/ && sudo update-ca-certificates
    Node apps such as Claude Code: NODE_EXTRA_CA_CERTS=/path/to/novadesk-ca.crt`

func httpsCmd(args []string) error {
	if len(args) == 0 || args[0] == "status" {
		return httpsStatus()
	}
	switch args[0] {
	case "on", "off":
		on := args[0] == "on"
		if on {
			if c, _ := gateway.ImportedFiles(); c == "" {
				if _, _, err := gateway.CA(); err != nil {
					return err
				}
			}
		}
		if err := settings.SetHTTPS(on); err != nil {
			return err
		}
		if !on {
			fmt.Println("HTTPS off: other computers call novadesk at http:// again")
			if gateway.TLSOn() {
				fmt.Println("(still served over https://: --tls-cert or mTLS is on)")
			}
			return nil
		}
		fmt.Println("HTTPS on: novadesk answers at https:// too; this computer may still call http://")
		return httpsStatus()
	case "trust", "untrust":
		if len(args) != 1 {
			return errors.New("usage: novadesk https " + args[0])
		}
		var t gateway.LocalTrust
		var err error
		if args[0] == "trust" {
			t, err = gateway.TrustLocal()
		} else {
			t, err = gateway.UntrustLocal()
		}
		if errors.Is(err, gateway.ErrTrustCanceled) {
			fmt.Println("canceled: nothing changed")
			return nil
		}
		if err != nil {
			return err
		}
		printTrust(t)
		if t.Trusted && !gateway.TLSOn() {
			fmt.Println("HTTPS is off: novadesk https on to serve " + gateway.LocalURL())
		}
		return nil
	case "import":
		if len(args) < 2 {
			return errors.New("usage: novadesk https import <cert.pem> [<key.pem>…]")
		}
		var files [][]byte
		for _, f := range args[1:] {
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			files = append(files, b)
		}
		if err := gateway.ImportCert(files...); err != nil {
			return err
		}
		fmt.Println("imported: other computers are served this certificate over https://")
		if !gateway.HTTPSOn() && !gateway.TLSOn() {
			fmt.Println("HTTPS is off: novadesk https on to serve it")
		}
		return httpsStatus()
	case "remove":
		if err := gateway.RemoveImportedCert(); err != nil {
			return err
		}
		fmt.Println("removed: novadesk's CA signs the certificate served")
		return nil
	case "ca":
		rest, out, err := outFlag(args[1:])
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return errors.New("usage: novadesk https ca [--out <folder>]")
		}
		b, fp, err := gateway.CA()
		if err != nil {
			return err
		}
		if out == "" {
			out = downloadsDir()
		}
		p := filepath.Join(out, "novadesk-ca.crt")
		if err := mtls.WriteFile(p, b, 0o644); err != nil {
			return err
		}
		fmt.Println(p)
		fmt.Println("  SHA-256 " + fp)
		return nil
	}
	return fmt.Errorf("novadesk https: unknown %q\n%s", args[0], httpsUsage)
}

func httpsStatus() error {
	state := "off"
	if gateway.HTTPSOn() {
		state = "on"
	}
	fmt.Println("HTTPS " + state)
	if !gateway.TLSOn() {
		return nil
	}
	fmt.Println("  this computer " + gateway.LocalURL())
	printTrust(gateway.LocalTrustNow())
	c, err := gateway.ServedCert()
	if err != nil {
		return err
	}
	from := map[string]string{"files": "--tls-cert " + c.File, "imported": "imported", "novadesk": "novadesk's CA"}[c.From]
	fmt.Printf("  certificate  %s · %s · until %s\n", from, strings.Join(c.Names, ", "), c.Until.Format("2006-01-02"))
	if c.From == "novadesk" {
		_, fp, err := gateway.CA()
		if err != nil {
			return err
		}
		fmt.Println("  CA           " + gateway.MTLSStore().CAFile())
		fmt.Println("  SHA-256      " + fp)
		fmt.Println("  trust it on each computer that calls novadesk: novadesk https --help")
	}
	return nil
}

// printTrust says whether this computer trusts novadesk's local CA.
func printTrust(t gateway.LocalTrust) {
	switch {
	case t.Trusted:
		fmt.Println("  trusted on this computer · local CA " + t.File)
		fmt.Println("  SHA-256      " + t.Fingerprint)
		fmt.Println("  Node apps    NODE_EXTRA_CA_CERTS=" + t.File)
	case t.Command != "":
		fmt.Println("  not trusted yet: run this, then novadesk https again")
		fmt.Println("    " + t.Command)
		fmt.Println("  SHA-256      " + t.Fingerprint)
	default:
		fmt.Println("  not trusted on this computer: novadesk https trust")
	}
}
