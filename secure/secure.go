package secure

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	logging "github.com/ovyon/os-agent/utils/log"
)

const (
	objectPath  = "/io/ovyon/os/SecureElement"
	ifaceName   = "io.ovyon.os.SecureElement"
	i2cBus      = "1"
	deviceAddr  = "0x60"
	seDevice    = "/dev/atmel"
	apparmorDir = "/etc/apparmor.d/ovyon"
)

type secureElement struct {
	conn *dbus.Conn
}

func (s secureElement) HasSecureElement() (bool, *dbus.Error) {
	_, err := os.Stat(seDevice)
	if err == nil {
		return true, nil
	}

	out, err := exec.Command("i2cdetect", "-y", i2cBus, deviceAddr).CombinedOutput()
	if err != nil {
		return false, nil
	}
	return strings.Contains(string(out), "60"), nil
}

func (s secureElement) GenerateKey(slot int) (string, *dbus.Error) {
	out, err := exec.Command("python3", "-c",
		fmt.Sprintf(`
import asyncio
from cryptoauthlib import *
cfg = cfg_ateccx08a_i2c_default()
cfg.cfg.i2c.bus = %s
cfg.cfg.i2c.addr = %s
cfg.cfg.i2c.iface = ATCA_I2C_IFACE
init(cfg)
info = asyncio.run(get_revision())
key = atcab_genkey(%d)
print(key)
`, i2cBus, deviceAddr, slot)).CombinedOutput()

	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("generate key slot %d: %s: %w", slot, string(out), err))
	}
	return strings.TrimSpace(string(out)), nil
}

func (s secureElement) AppArmorLoad(profile string) *dbus.Error {
	profilePath := fmt.Sprintf("%s/%s", apparmorDir, profile)
	if _, err := os.Stat(profilePath); err != nil {
		return dbus.MakeFailedError(fmt.Errorf("profile %s not found: %w", profile, err))
	}

	out, err := exec.Command("apparmor_parser", "-r", "-W", profilePath).CombinedOutput()
	if err != nil {
		return dbus.MakeFailedError(fmt.Errorf("apparmor_parser: %s: %w", string(out), err))
	}

	logging.Info.Printf("AppArmor profile loaded: %s", profile)
	return nil
}

func InitializeDBus(conn *dbus.Conn) {
	d := secureElement{conn: conn}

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
