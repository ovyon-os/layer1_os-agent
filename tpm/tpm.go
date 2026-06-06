package tpm

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	logging "github.com/ovyon/os-agent/utils/log"
)

const (
	objectPath = "/io/ovyon/os/TPM"
	ifaceName  = "io.ovyon.os.TPM"
	tpmDevice  = "/dev/tpm0"
	certDir    = "/mnt/data/ovyon/certs"
)

type tpm struct {
	conn *dbus.Conn
}

func (t tpm) HasTPM() (bool, *dbus.Error) {
	_, err := os.Stat(tpmDevice)
	return err == nil, nil
}

func (t tpm) Provision() (string, *dbus.Error) {
	if err := os.MkdirAll(certDir, 0700); err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("cert dir: %w", err))
	}

	out, err := exec.Command("tpm2_createprimary", "-C", "e", "-g", "sha256", "-G", "rsa2048", "-c", filepath.Join(certDir, "primary.ctx")).CombinedOutput()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("tpm2_createprimary: %s: %w", string(out), err))
	}

	ekPub := filepath.Join(certDir, "ek.pub")
	out, err = exec.Command("tpm2_createek", "-c", filepath.Join(certDir, "primary.ctx"), "-u", ekPub, "-G", "rsa2048").CombinedOutput()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("tpm2_createek: %s: %w", string(out), err))
	}

	akPub := filepath.Join(certDir, "ak.pub")
	out, err = exec.Command("tpm2_createak", "-C", filepath.Join(certDir, "primary.ctx"), "-c", filepath.Join(certDir, "ak.ctx"), "-u", akPub, "-G", "rsa2048", "-g", "sha256").CombinedOutput()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("tpm2_createak: %s: %w", string(out), err))
	}

	logging.Info.Printf("TPM provisioned: EK=%s AK=%s", ekPub, akPub)
	return ekPub, nil
}

func (t tpm) Sign(data []byte) ([]byte, *dbus.Error) {
	akCtx := filepath.Join(certDir, "ak.ctx")
	if _, err := os.Stat(akCtx); err != nil {
		return nil, dbus.MakeFailedError(fmt.Errorf("AK not provisioned: %w", err))
	}

	sigFile := filepath.Join(certDir, "sig.bin")
	msgFile := filepath.Join(certDir, "msg.bin")
	if err := os.WriteFile(msgFile, data, 0600); err != nil {
		return nil, dbus.MakeFailedError(fmt.Errorf("write msg: %w", err))
	}

	out, err := exec.Command("tpm2_sign", "-c", akCtx, "-g", "sha256", "-d", "-m", msgFile, "-f", "plain", "-s", sigFile).CombinedOutput()
	if err != nil {
		return nil, dbus.MakeFailedError(fmt.Errorf("tpm2_sign: %s: %w", string(out), err))
	}

	sig, err := os.ReadFile(sigFile)
	if err != nil {
		return nil, dbus.MakeFailedError(fmt.Errorf("read sig: %w", err))
	}

	return sig, nil
}

func InitializeDBus(conn *dbus.Conn) {
	d := tpm{conn: conn}

	err := conn.Export(d, objectPath, ifaceName)
	if err != nil {
		logging.Critical.Panic(err)
	}

	node := &introspect.Node{
		Name: objectPath,
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			{
				Name:    ifaceName,
				Methods: introspect.Methods(d),
			},
		},
	}

	err = conn.Export(introspect.NewIntrospectable(node), objectPath, "org.freedesktop.DBus.Introspectable")
	if err != nil {
		logging.Critical.Panic(err)
	}

	logging.Info.Printf("Exposing object %s with interface %s ...", objectPath, ifaceName)
}
