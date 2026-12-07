package input

import (
	"cmp"
	"fmt"

	"slices"
	"syscall"
	"unsafe"
)

const (
	rawMouse    = 0
	rawKeyboard = 1
	rawError    = ^uint32(0)
	rawName     = 0x20000007 // RIDI_DEVICENAME

	deviceDescription  = 0x00 // SPDRP_DEVICEDESC
	deviceFriendlyName = 0x0c // SPDRP_FRIENDLYNAME
)

var (
	getRawInputDeviceList = user32.NewProc("GetRawInputDeviceList")
	getRawInputDeviceInfo = user32.NewProc("GetRawInputDeviceInfoW")

	setupAPI                 = syscall.NewLazyDLL("setupapi.dll")
	createDeviceInfoList     = setupAPI.NewProc("SetupDiCreateDeviceInfoList")
	destroyDeviceInfoList    = setupAPI.NewProc("SetupDiDestroyDeviceInfoList")
	openDeviceInterface      = setupAPI.NewProc("SetupDiOpenDeviceInterfaceW")
	getDeviceInterfaceDetail = setupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW")
	getDeviceRegistryValue   = setupAPI.NewProc("SetupDiGetDeviceRegistryPropertyW")
)

type rawDevice struct {
	handle uintptr
	kind   uint32
}

type desktopDevice struct {
	handle uintptr
	path   string
	name   string
}

type desktopDevices struct {
	keyboards []desktopDevice
	mice      []desktopDevice
}

type Devices struct {
	Controllers     []Device
	Keyboards, Mice []string
}

func List() (Devices, error) {
	var result Devices
	err := withDirectInput(func(_ *directInput, controllers []controller) error {
		for i, c := range controllers {
			result.Controllers = append(result.Controllers, controllerIdentity(i+1, c))
		}
		devices, err := listDesktopDevices()
		if err != nil {
			return err
		}
		for _, d := range devices.keyboards {
			result.Keyboards = append(result.Keyboards, d.name)
		}
		for _, d := range devices.mice {
			result.Mice = append(result.Mice, d.name)
		}
		return nil
	})
	return result, err
}

func listDesktopDevices() (desktopDevices, error) {
	rawDevices, err := listRawDevices()
	if err != nil {
		return desktopDevices{}, err
	}
	deviceInfo, _, _ := createDeviceInfoList.Call(0, 0)
	if deviceInfo != ^uintptr(0) {
		defer destroyDeviceInfoList.Call(deviceInfo)
	}

	var devices desktopDevices
	for _, raw := range rawDevices {
		var group *[]desktopDevice
		var fallback string
		switch raw.kind {
		case rawKeyboard:
			group, fallback = &devices.keyboards, "Keyboard"
		case rawMouse:
			group, fallback = &devices.mice, "Mouse"
		default:
			continue
		}
		path := rawDevicePath(raw.handle)
		name := desktopDeviceName(deviceInfo, path)
		if name == "" {
			name = fallback
		}
		*group = append(*group, desktopDevice{handle: raw.handle, path: path, name: name})
	}
	for _, group := range [][]desktopDevice{devices.keyboards, devices.mice} {
		slices.SortFunc(group, func(a, b desktopDevice) int {
			return cmp.Or(cmp.Compare(a.name, b.name), cmp.Compare(a.path, b.path), cmp.Compare(a.handle, b.handle))
		})
	}
	return devices, nil
}

func listRawDevices() ([]rawDevice, error) {
	entrySize := unsafe.Sizeof(rawDevice{})
	for range 3 {
		var count uint32
		result, _, err := getRawInputDeviceList.Call(0, uintptr(unsafe.Pointer(&count)), entrySize)
		if uint32(result) == rawError {
			return nil, fmt.Errorf("could not count Raw Input devices (%w)", err)
		}
		if count == 0 {
			return nil, nil
		}
		devices := make([]rawDevice, count)
		result, _, err = getRawInputDeviceList.Call(uintptr(unsafe.Pointer(&devices[0])), uintptr(unsafe.Pointer(&count)), entrySize)
		if uint32(result) != rawError {
			return devices[:result], nil
		}
		if err != syscall.ERROR_INSUFFICIENT_BUFFER {
			return nil, fmt.Errorf("could not list Raw Input devices (%w)", err)
		}
		// The list can grow between calls when a device connects.
	}
	return nil, fmt.Errorf("the Raw Input device list kept changing. Run simbind list again")
}

func rawDevicePath(handle uintptr) string {
	var count uint32
	result, _, _ := getRawInputDeviceInfo.Call(handle, rawName, 0, uintptr(unsafe.Pointer(&count)))
	if uint32(result) == rawError || count == 0 {
		return ""
	}
	path := make([]uint16, count)
	result, _, _ = getRawInputDeviceInfo.Call(handle, rawName, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&count)))
	if uint32(result) == rawError {
		return ""
	}
	return syscall.UTF16ToString(path)
}

// SP_DEVICE_INTERFACE_DATA and SP_DEVINFO_DATA share this layout.
type setupDeviceData struct {
	size     uint32
	class    syscall.GUID
	value    uint32
	reserved uintptr
}

func desktopDeviceName(deviceInfo uintptr, path string) string {
	if deviceInfo == ^uintptr(0) || path == "" {
		return ""
	}
	interfacePath, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	interfaceData := setupDeviceData{size: uint32(unsafe.Sizeof(setupDeviceData{}))}
	opened, _, _ := openDeviceInterface.Call(deviceInfo, uintptr(unsafe.Pointer(interfacePath)), 0,
		uintptr(unsafe.Pointer(&interfaceData)))
	if opened == 0 {
		return ""
	}
	device := setupDeviceData{size: uint32(unsafe.Sizeof(setupDeviceData{}))}
	var detailSize uint32
	// Passing no interface detail buffer requests only the underlying device data.
	_, _, err = getDeviceInterfaceDetail.Call(deviceInfo, uintptr(unsafe.Pointer(&interfaceData)), 0, 0,
		uintptr(unsafe.Pointer(&detailSize)), uintptr(unsafe.Pointer(&device)))
	if err != syscall.ERROR_INSUFFICIENT_BUFFER {
		return ""
	}
	var value [256]uint16
	for _, property := range []uintptr{deviceFriendlyName, deviceDescription} {
		ok, _, _ := getDeviceRegistryValue.Call(deviceInfo, uintptr(unsafe.Pointer(&device)), property, 0,
			uintptr(unsafe.Pointer(&value[0])), unsafe.Sizeof(value), 0)
		if ok != 0 {
			if name := syscall.UTF16ToString(value[:]); name != "" {
				return name
			}
		}
	}
	return ""
}
