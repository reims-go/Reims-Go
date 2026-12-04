//go:build windows

// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Nwflower/reims-go/internal/atomicfile"
	"github.com/Nwflower/reims-go/pkg/pluginsdk"
)

type fakeHost struct {
	platformHost
	running bool
	pid     int
	err     error
}

func (h *fakeHost) InitInfo() pluginsdk.InitInfo {
	return pluginsdk.InitInfo{Locale: "en-US"}
}

func (h *fakeHost) IsVMProcessRunning(_ context.Context, pid int) (bool, error) {
	h.pid = pid
	return h.running, h.err
}

func TestSessionStateAndNormalRelease(t *testing.T) {
	data := t.TempDir()
	dir, err := os.MkdirTemp(data, "usb-session-")
	if err != nil {
		t.Fatal(err)
	}
	record := sessionRecord{Dir: filepath.Base(dir), VM: vmEntry{Name: "tahoe"},
		Device: usbEntry{Key: "opaque", Name: "USB device"}, PID: 42, Started: time.Now()}
	if err := atomicfile.WriteJSON(filepath.Join(data, activeFile), record, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.WriteJSON(filepath.Join(dir, stateFile), helperState{Phase: "attached", PID: 42, DescriptorRead: true}, 0o600); err != nil {
		t.Fatal(err)
	}
	host := &fakeHost{running: true}
	p := &plugin{host: host}
	result, err := p.sessionStatus(context.Background(), data)
	if err != nil || !result.Active || result.Phase != "attached" || !result.DescriptorRead || host.pid != 42 {
		t.Fatalf("unexpected active session: %+v, %v", result, err)
	}
	if err := requestRelease(data, record.Dir); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dir, cancelFile))
	if err != nil || len(content) != 0 {
		t.Fatalf("cancel file: %q, %v", content, err)
	}
	result, err = p.sessionStatus(context.Background(), data)
	if err != nil || !result.Active || !result.CancelRequested || result.Phase != "attached" {
		t.Fatalf("request must not fabricate a release: %+v, %v", result, err)
	}
	host.err = errors.New("host temporarily unavailable")
	result, err = p.sessionStatus(context.Background(), data)
	if err != nil || !result.Active {
		t.Fatalf("unknown helper liveness must keep the session active: %+v, %v", result, err)
	}
	host.err, host.running = nil, false
	result, err = p.sessionStatus(context.Background(), data)
	if err != nil || result.Active || result.Phase != "error" {
		t.Fatalf("unexpected interrupted state: %+v, %v", result, err)
	}
	if err := atomicfile.WriteJSON(filepath.Join(dir, stateFile), helperState{Phase: "released"}, 0o600); err != nil {
		t.Fatal(err)
	}
	result, err = p.sessionStatus(context.Background(), data)
	if err != nil || result.Active || result.Phase != "released" {
		t.Fatalf("unexpected terminal state: %+v, %v", result, err)
	}
}

func TestResolveBundleAcceptsKitOrHelperFolder(t *testing.T) {
	kit := t.TempDir()
	root := filepath.Join(kit, "Windows-USB")
	for _, path := range []string{"deps/python/python.exe", "deps/powershell/pwsh.exe", "scripts/attach.py",
		"scripts/qmp-relay.exe", "deps/libusb-win32/bin/amd64/libusb0.sys", "deps/libusb-win32/bin/amd64/libusb0.dll"} {
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{kit, root} {
		b, err := resolveBundle(path)
		if err != nil || b.Root != root || filepath.Base(b.Driver) != "amd64" {
			t.Fatalf("unexpected bundle: %+v, %v", b, err)
		}
	}
	if _, err := resolveBundle(filepath.Join(kit, "absent")); err == nil {
		t.Fatal("missing bundle was accepted")
	}
}

type unavailableVMList struct {
	platformHost
	err error
}

func (h unavailableVMList) CallHost(_ context.Context, _ string, _, _ any) error {
	return h.err
}

func TestLegacyVMListRejectsUnrelatedPID(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "fake-vm")
	registry := filepath.Join(root, "config", "reims-ctl")
	for _, path := range []string{dir, registry} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	vm := fmt.Sprintf("[[vm]]\nname = \"fixture\"\ndir = %q\n", filepath.ToSlash(dir))
	if err := os.WriteFile(filepath.Join(registry, "vms.toml"), []byte(vm), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "qemu.pid"), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	p := &plugin{host: unavailableVMList{err: errors.New("rpc error -32000: method not found: host/vm.list")}}
	list, err := p.listVMs(context.Background(), root)
	if err != nil || len(list) != 1 || list[0].Name != "fixture" || list[0].State != "stopped" {
		t.Fatalf("unexpected legacy inventory: %+v, %v", list, err)
	}
	p.host = unavailableVMList{err: errors.New("permission denied")}
	if _, err := p.listVMs(context.Background(), root); err == nil {
		t.Fatal("permission error must not trigger local inventory fallback")
	}
}
