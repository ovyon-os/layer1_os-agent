package ota

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	logging "github.com/ovyon/os-agent/utils/log"
)

const (
	objectPath    = "/io/ovyon/os/OTA"
	ifaceName     = "io.ovyon.os.OTA"
	otaManager    = "/usr/lib/ota/ota_manager.sh"
	updateDir     = "/mnt/data/ovyon/updates"
	activeSlotSym = "/mnt/data/ovyon/active_slot"
)

type ota struct {
	conn *dbus.Conn
}

func (o ota) Check() (string, *dbus.Error) {
	out, err := exec.Command(otaManager, "check").CombinedOutput()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("check OTA: %s: %w", string(out), err))
	}
	return strings.TrimSpace(string(out)), nil
}

func (o ota) Apply(swuPath string) (string, *dbus.Error) {
	if err := os.MkdirAll(updateDir, 0700); err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("update dir: %w", err))
	}

	dst := filepath.Join(updateDir, "update.swu")
	input, err := os.ReadFile(swuPath)
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("read SWU: %w", err))
	}
	if err := os.WriteFile(dst, input, 0600); err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("copy SWU: %w", err))
	}

	out, err := exec.Command(otaManager, "apply", dst).CombinedOutput()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("apply OTA: %s: %w", string(out), err))
	}
	return strings.TrimSpace(string(out)), nil
}

func (o ota) Rollback() (string, *dbus.Error) {
	out, err := exec.Command(otaManager, "rollback").CombinedOutput()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("rollback OTA: %s: %w", string(out), err))
	}
	return strings.TrimSpace(string(out)), nil
}

func (o ota) ActiveSlot() (string, *dbus.Error) {
	data, err := os.ReadFile(activeSlotSym)
	if err != nil {
		return "unknown", nil
	}
	return strings.TrimSpace(string(data)), nil
}

func InitializeDBus(conn *dbus.Conn) {
	d := ota{conn: conn}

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
