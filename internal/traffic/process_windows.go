package traffic

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"sismo/internal/model"
)

const (
	systemPID       = 4
	servicesRefresh = 20 * time.Second
	cacheLifetime   = 2 * time.Minute
)

type identity struct {
	app  model.App
	seen time.Time
}

type identifier struct {
	mutex     sync.Mutex
	cache     map[uint32]identity
	services  map[uint32][]serviceInfo
	refreshed time.Time
	folders   []folder
	windir    string
}

func newIdentifier() *identifier {
	id := &identifier{cache: map[uint32]identity{}, services: map[uint32][]serviceInfo{}, windir: strings.ToLower(os.Getenv("SystemRoot"))}
	for _, name := range []string{"LOCALAPPDATA", "APPDATA", "USERPROFILE", "ProgramFiles(x86)", "ProgramFiles", "ProgramData", "SystemRoot"} {
		id.folders = append(id.folders, folder{name, os.Getenv(name)})
	}
	return id
}

func (i *identifier) app(pid uint32) model.App {
	i.mutex.Lock()
	defer i.mutex.Unlock()
	now := time.Now()
	if known, ok := i.cache[pid]; ok && now.Sub(known.seen) < cacheLifetime {
		return known.app
	}
	app, found := i.resolve(pid, now)
	if known, ok := i.cache[pid]; ok && !found {
		app = known.app
	}
	i.cache[pid] = identity{app, now}
	return app
}

func (i *identifier) forget(active map[uint32]bool) {
	i.mutex.Lock()
	defer i.mutex.Unlock()
	for pid, known := range i.cache {
		if !active[pid] && time.Since(known.seen) > cacheLifetime {
			delete(i.cache, pid)
		}
	}
}

func (i *identifier) resolve(pid uint32, now time.Time) (model.App, bool) {
	if pid == 0 || pid == systemPID {
		return model.App{Key: "system", Name: "Windows (sistema)", Publisher: "Microsoft Corporation", Kind: model.AppSystem}, true
	}
	path, err := imagePath(pid)
	if err != nil {
		return model.App{Key: "unknown", Name: "Programa encerrado", Kind: model.AppProgram}, false
	}
	shown := hideUser(path, i.folders)
	if strings.EqualFold(baseName(path), "svchost.exe") {
		if now.Sub(i.refreshed) > servicesRefresh || i.services[pid] == nil {
			if services, err := listServices(); err == nil {
				i.services, i.refreshed = services, now
			}
		}
		return serviceApp(i.services[pid], shown), true
	}
	description, publisher := versionInfo(path)
	system := i.windir != "" && strings.HasPrefix(strings.ToLower(path), i.windir+`\`)
	app := programApp(path, description, publisher, system)
	app.Path = shown
	return app, true
}

func imagePath(pid uint32) (string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buffer[:size]), nil
}

func versionInfo(path string) (string, string) {
	var ignored windows.Handle
	size, err := windows.GetFileVersionInfoSize(path, &ignored)
	if err != nil || size == 0 {
		return "", ""
	}
	block := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&block[0])); err != nil {
		return "", ""
	}
	var languages *[2]uint16
	var length uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&block[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&languages), &length); err != nil || length < 4 {
		return "", ""
	}
	read := func(field string) string {
		var text *uint16
		var length uint32
		query := fmt.Sprintf(`\StringFileInfo\%04x%04x\%s`, languages[0], languages[1], field)
		if err := windows.VerQueryValue(unsafe.Pointer(&block[0]), query, unsafe.Pointer(&text), &length); err != nil || length == 0 {
			return ""
		}
		return windows.UTF16ToString(unsafe.Slice(text, length))
	}
	return read("FileDescription"), read("CompanyName")
}

func listServices() (map[uint32][]serviceInfo, error) {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil, err
	}
	defer windows.CloseServiceHandle(manager)
	var needed, count uint32
	buffer := make([]byte, 256<<10)
	for {
		err = windows.EnumServicesStatusEx(manager, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32, windows.SERVICE_ACTIVE, &buffer[0], uint32(len(buffer)), &needed, &count, nil, nil)
		if err != windows.ERROR_MORE_DATA {
			break
		}
		buffer = make([]byte, len(buffer)+int(needed))
	}
	if err != nil {
		return nil, err
	}
	out := map[uint32][]serviceInfo{}
	if count == 0 {
		return out, nil
	}
	for _, s := range unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buffer[0])), count) {
		pid := s.ServiceStatusProcess.ProcessId
		out[pid] = append(out[pid], serviceInfo{windows.UTF16PtrToString(s.ServiceName), windows.UTF16PtrToString(s.DisplayName)})
	}
	return out, nil
}
